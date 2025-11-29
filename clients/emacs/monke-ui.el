;;; monke-ui.el --- Buffer and display management -*- lexical-binding: t; -*-

;; Copyright (C) 2025

;; Author: Miguel Guedes <miguel.a.guedes@gmail.com>
;; Keywords: tools, ai, agent

;;; Commentary:

;; UI and display management for Monke sessions.
;;
;; Provides buffer creation, rendering, and formatting for session transcripts.
;; View-level behavior (such as how a session buffer is shown or hidden) is
;; intentionally decoupled from session state via
;; `monke-session-display-function' and `monke-session-hide-view-function' so
;; that optional extensions (e.g. a posframe frontend) can integrate without the
;; core UI code depending on them.
;;
;; The current implementation intentionally models a lightweight, REPL-style
;; transcript with a single editable input area at the bottom of each session
;; buffer.  In the future, this module could evolve towards a more structured
;; `widget.el'-driven UI similar to Emacs' Custom buffers, where sections,
;; groups, and sub-groups are represented as first-class widgets (for example
;; collapsible tool-call sections or grouped system messages).  Adopting a
;; widget-based layout would enable richer interactions (folding, per-section
;; actions, discoverable buttons) while keeping the underlying session model and
;; public API decoupled from the specific presentation chosen here.

;;; Code:

(require 'cl-lib)
(require 'monke-session)

;;; Faces

(defface monke-user-face
  '((t :inherit font-lock-keyword-face :weight bold))
  "Face for user messages."
  :group 'monke)

(defface monke-assistant-face
  '((t :inherit default))
  "Face for assistant messages."
  :group 'monke)

(defface monke-tool-face
  '((t :inherit font-lock-function-name-face))
  "Face for tool call names."
  :group 'monke)

(defface monke-tool-success-face
  '((t :inherit success))
  "Face for successful tool calls."
  :group 'monke)

(defface monke-tool-failure-face
  '((t :inherit error))
  "Face for failed tool calls."
  :group 'monke)

(defface monke-system-face
  '((t :inherit font-lock-comment-face :slant italic))
  "Face for system messages."
  :group 'monke)

(defface monke-separator-face
  '((t :inherit font-lock-comment-delimiter-face))
  "Face for separators."
  :group 'monke)

;; Buffer-local session and layout state

(defvar-local monke-ui--session nil
  "The monke-session associated with this buffer.")

(defvar-local monke-ui--assistant-start nil
  "Marker for the start of the current assistant message.")

(defvar-local monke-ui--assistant-end nil
  "Marker for the end of the current assistant message.")

(defvar-local monke-ui--input-anchor nil
  "Marker for the start of the input block (separator and label).")

(defvar-local monke-ui--input-start nil
  "Marker for the start of the editable input area.")

(defvar-local monke-ui--inhibit-protection nil
  "Internal flag to temporarily disable layout write protection.")

(defmacro monke-ui--with-layout-unprotected (&rest body)
  "Execute BODY with transcript/layout write protection disabled.

This temporarily disables the before-change guard and read-only
properties so that core UI code can safely mutate the header and
transcript regions while keeping them protected from user edits."
  (declare (indent 0) (debug t))
  `(let ((inhibit-read-only t)
         (monke-ui--inhibit-protection t))
     ,@body))

;;; Buffer management

(defun monke-ui-get-or-create-buffer (session)
  "Return SESSION's transcript buffer, creating it if needed.

Ensures the buffer runs `monke-session-mode', is associated with
SESSION, has its header inserted when empty, and is registered as
a Monke-managed buffer for project lifetime tracking."
  (let* ((existing (and session (oref session buffer)))
         (buffer (and (buffer-live-p existing) existing)))
    (unless buffer
      (let* ((session-id (oref session id))
             (base-name (format "*monke-session-%s*" session-id))
             (candidate (get-buffer base-name)))
        ;; Never reuse a buffer that is already associated with another session.
        (when candidate
          (with-current-buffer candidate
            (when (and (boundp 'monke-ui--session)
                       monke-ui--session
                       (not (eq monke-ui--session session)))
              (setq candidate (generate-new-buffer base-name)))))
        (setq buffer candidate)
        (unless buffer
          (setq buffer (get-buffer-create base-name))
          (with-current-buffer buffer
            (monke-session-mode)))))
    (with-current-buffer buffer
      (setq-local monke-ui--session session)
      (when (= (point-min) (point-max))
        (monke-ui--insert-header session))
      (monke-session-register-managed-buffer session buffer))
    (oset session buffer buffer)
    buffer))

(defun monke-ui-clear-buffer (buffer)
  "Clear contents of BUFFER."
  (with-current-buffer buffer
    (monke-ui--with-layout-unprotected
     (erase-buffer)
     (setq monke-ui--assistant-start nil
           monke-ui--assistant-end nil
           monke-ui--input-start nil
           monke-ui--input-anchor nil)
     (when (boundp 'monke-ui--session)
       (monke-ui--insert-header monke-ui--session)))))

(defvar-local monke-ui--input-anchor nil
  "Marker for the start of the input block (separator and label).")

(defvar-local monke-ui--input-start nil
  "Marker for the start of the editable input area.")
(defun monke-ui--insert-input-area ()
  "Insert the input separator and initialise the input area."
  (monke-ui--with-layout-unprotected
   ;; Ensure we start on a fresh line, then create a visual gap
   ;; line that separates transcript from the input block.
   (unless (bolp)
     (insert (propertize "\n" 'read-only t)))
   (let ((anchor (point)))
     (insert (propertize "\n" 'read-only t))
     (setq monke-ui--input-anchor (copy-marker anchor t)))
   (insert (propertize (make-string 80 ?─)
                       'face 'monke-separator-face
                       'read-only t))
   (insert (propertize "\n" 'read-only t))
   (insert (propertize "Input:\n"
                       'face 'monke-system-face
                       'read-only t))
   ;; Prevent the `read-only' property on the input label from
   ;; extending into the editable input area.
   (put-text-property (1- (point)) (point) 'rear-nonsticky t)
   ;; After inserting the input block, set marker for the first
   ;; editable character in the input area.
   (setq monke-ui--input-start (point-marker))))

(defun monke-ui--ensure-input-area ()
  "Ensure the current buffer has an input area and return the transcript insertion point.

The returned position is where transcript text (user/assistant
messages, tool output, system banners, etc.) should be inserted so
that it appears above the input block."
  (unless (and monke-ui--input-anchor monke-ui--input-start)
    (goto-char (point-max))
    (monke-ui--insert-input-area))
  (marker-position monke-ui--input-anchor))

(defun monke-ui--input-bounds ()
  "Return a cons cell (START . END) for the editable input area.

When no input area exists yet, return nil."
  (when monke-ui--input-start
    (cons monke-ui--input-start (point-max))))

(defun monke-ui--insert-header (session)
  "Insert header information for SESSION."
  (monke-ui--with-layout-unprotected
   (insert (propertize (format "Session: %s  Kind: %s\n"
                               (oref session id)
                               (oref session kind))
                       'face 'monke-system-face
                       'read-only t))
   (insert (propertize (format "Project: %s\n"
                               (oref session project-root))
                       'face 'monke-system-face
                       'read-only t))
   (insert (propertize (format "File: %s\n"
                               (or (oref session file-path) "-"))
                       'face 'monke-system-face
                       'read-only t))
   (insert (propertize (format "Working Directory: %s\n"
                               (oref session cwd))
                       'face 'monke-system-face
                       'read-only t))
   (insert (propertize (make-string 80 ?─)
                       'face 'monke-separator-face
                       'read-only t))
   (insert (propertize "\n\n" 'read-only t))
   (monke-ui--insert-input-area)))

;;; Rendering functions

(defun monke-ui-render-user-message (buffer text)
  "Render user message TEXT to BUFFER."
  (with-current-buffer buffer
    (monke-ui--with-layout-unprotected
     (let* ((insert-pos (monke-ui--ensure-input-area))
            (at-end (= (point) (point-max))))
       (goto-char insert-pos)
       (let ((start (point)))
         (insert (propertize "\n▶ User:\n"
                             'face 'monke-user-face
                             'read-only t))
         (insert (propertize (monke-ui--render-markdown (string-trim text))
                             'read-only t))
         (insert (propertize "\n\n" 'read-only t))
         (add-text-properties start (point) '(read-only t)))
       (when at-end
         (goto-char (point-max))
         (when-let ((window (get-buffer-window buffer)))
           (set-window-point window (point-max))))))))

(defun monke-ui-render-assistant-message (buffer full-text)
  "Render FULL-TEXT as the current assistant message in BUFFER.
Re-renders the entire message so that context-sensitive formatting
sees the whole content."
  (with-current-buffer buffer
    (monke-ui--with-layout-unprotected
     (let ((at-end (= (point) (point-max))))
       (let ((insert-pos (monke-ui--ensure-input-area)))
         (goto-char insert-pos))

       ;; Insert header if this is the first assistant chunk in this turn.
       (unless monke-ui--assistant-start
         (insert (propertize "◀ Assistant:\n"
                             'face 'monke-assistant-face
                             'read-only t))
         (setq monke-ui--assistant-start (point)
               monke-ui--assistant-end   (point)))

       ;; Delete previous assistant message content, if any.
       (when (and monke-ui--assistant-start monke-ui--assistant-end)
         (delete-region monke-ui--assistant-start monke-ui--assistant-end)
         (goto-char monke-ui--assistant-start))

       ;; Insert the fully accumulated assistant text.
       (let ((start (point)))
         (insert (propertize (monke-ui--render-markdown full-text)
                             'read-only t))
         (setq monke-ui--assistant-end (point))
         (put-text-property start monke-ui--assistant-end 'monke-assistant-active t))

       ;; Auto-scroll if we were at end.
       (when at-end
         (goto-char (point-max))
         (when-let ((window (get-buffer-window buffer)))
           (set-window-point window (point-max))))))))

(defun monke-ui-render-assistant-chunk (buffer text)
  "Render assistant text chunk TEXT to BUFFER."
  (with-current-buffer buffer
    (monke-ui--with-layout-unprotected
     (let ((at-end (= (point) (point-max))))
       (let ((insert-pos (monke-ui--ensure-input-area)))
         (goto-char insert-pos))

       ;; Insert "Assistant:" header if this is the first chunk
       (unless (get-text-property (1- (point-max)) 'monke-assistant-active)
         (insert (propertize "◀ Assistant:\n"
                             'face 'monke-assistant-face
                             'read-only t))
         (put-text-property (- (point) 14) (point) 'monke-assistant-active t))

       ;; Insert the text chunk
       (let ((start (point)))
         (insert (propertize text 'face 'monke-assistant-face 'read-only t))
         (put-text-property start (point) 'monke-assistant-active t))

       ;; Auto-scroll if at end
       (when at-end
         (goto-char (point-max))
         (when-let ((window (get-buffer-window buffer)))
           (set-window-point window (point-max))))))))

(defun monke-ui-render-tool-call (buffer tool-call)
  "Render new tool call TOOL-CALL to BUFFER."
  (with-current-buffer buffer
    (monke-ui--with-layout-unprotected
     (let ((tool-id (oref tool-call id))
           (name (oref tool-call name)))
       (let ((insert-pos (monke-ui--ensure-input-area)))
         (goto-char insert-pos))
       (insert (propertize "\n" 'read-only t))
       (let ((start (point)))
         (insert (propertize (format "  [TOOL] %s" (or name "Unknown"))
                             'face 'monke-tool-face
                             'read-only t))
         (insert (propertize " ● running...\n"
                             'face 'monke-system-face
                             'read-only t))

         ;; Store marker for this tool call
         (let ((marker (make-marker)))
           (set-marker marker start)
           (oset tool-call buffer-marker marker))

         ;; Add properties for later updates
         (put-text-property start (point) 'monke-tool-id tool-id)
         (put-text-property start (point) 'monke-tool-call tool-call)
         ;; Prevent tool properties from \"leaking\" onto following text:
         ;; the last character in the tool block is marked rear-nonsticky
         ;; so that subsequent insertions (e.g. assistant messages) do not
         ;; inherit `monke-tool-id' and get accidentally deleted when
         ;; updating the tool call.
         (when (> (point) start)
           (put-text-property (1- (point)) (point) 'rear-nonsticky t)))
       (insert (propertize "\n" 'read-only t))
       ;; A tool call visually separates assistant messages: any new
       ;; assistant text after this will start a fresh message below.
       (setq monke-ui--assistant-start nil
             monke-ui--assistant-end nil)))))

(defun monke-ui-update-tool-call (buffer tool-call)
  "Update existing tool call TOOL-CALL display in BUFFER."
  (with-current-buffer buffer
    (monke-ui--with-layout-unprotected
     (let ((marker (oref tool-call buffer-marker)))
       (when (and marker (marker-position marker))
         (save-excursion
           (goto-char marker)
           (let ((start (point))
                 (end (next-single-property-change (point) 'monke-tool-id nil (point-max))))
             ;; Delete old content
             (delete-region start end)

             ;; Render updated tool call
             (let ((status (oref tool-call status))
                   (name (or (oref tool-call title) (oref tool-call name)))
                   (output (oref tool-call output)))

               (insert (propertize (format "  [TOOL] %s" name)
                                   'face 'monke-tool-face
                                   'read-only t))
               (insert (propertize
                        (format " %s\n"
                                (pcase status
                                  ('completed "✓ completed")
                                  ('failed "✗ failed")
                                  (_ "● running...")))
                        'face (pcase status
                                ('completed 'monke-tool-success-face)
                                ('failed 'monke-tool-failure-face)
                                (_ 'monke-system-face))
                        'read-only t))

               ;; Show output if available
               (when (and output (> (length output) 0))
                 (insert (propertize (monke-ui--format-tool-output output)
                                     'face 'monke-system-face
                                     'read-only t)))

               ;; Restore marker
               (set-marker marker start)
               (put-text-property start (point) 'monke-tool-id (oref tool-call id))
               (put-text-property start (point) 'monke-tool-call tool-call)
               ;; As in `monke-ui-render-tool-call', prevent tool
               ;; properties from extending onto subsequent insertions.
               (when (> (point) start)
                 (put-text-property (1- (point)) (point) 'rear-nonsticky t))))))))))

(defun monke-ui-render-turn-end (buffer stop-reason)
  "Render turn end marker in BUFFER with STOP-REASON."
  (with-current-buffer buffer
    (monke-ui--with-layout-unprotected
     (let ((insert-pos (monke-ui--ensure-input-area)))
       (goto-char insert-pos))
     ;; Remove assistant-active property
     (remove-text-properties (point-min) (point-max) '(monke-assistant-active))
     ;; Reset assistant message tracking for next turn
     (setq monke-ui--assistant-start nil
           monke-ui--assistant-end   nil)
     (monke-ui--insert-system-banner
      (list (format "Turn completed: %s" stop-reason))
      :face 'monke-system-face
      :leading-blank t
      :separator-after t
      :trailing-blank t))))

(defun monke-ui-render-error (buffer error-message)
  "Render error ERROR-MESSAGE in BUFFER."
  (with-current-buffer buffer
    (monke-ui--with-layout-unprotected
     (let ((insert-pos (monke-ui--ensure-input-area)))
       (goto-char insert-pos))
     (monke-ui--insert-system-banner
      (list (format "ERROR: %s" error-message))
      :face 'error
      :leading-blank t
      :trailing-blank t))))

(defun monke-ui-render-system-message (buffer message)
  "Render a short system MESSAGE in BUFFER.

This is intended for one-off, inline system banners inside the
transcript (e.g. \"Session restarted. Previous conversation was
cleared.\") using `monke-system-face'.  It automatically appends
MESSAGE at the end of BUFFER, followed by a blank line.

Do not use this for structured headers or lifecycle markers that
require custom formatting (such as the session header inserted by
`monke-ui--insert-header' or the turn-end marker in
`monke-ui-render-turn-end'); those sites format multiple lines and
separators explicitly and should remain tailored."
  (with-current-buffer buffer
    (monke-ui--with-layout-unprotected
     (let ((insert-pos (monke-ui--ensure-input-area)))
       (goto-char insert-pos))
     (monke-ui--insert-system-banner
      (split-string message "\n")
      :face 'monke-system-face
      :trailing-blank t))))

(cl-defun monke-ui--insert-system-banner (lines &key (face 'monke-system-face) separator-after leading-blank trailing-blank)
  "Insert a system-style banner using LINES at point.

LINES is a list of strings; each string is inserted on its own
line using FACE.  When LEADING-BLANK is non-nil, insert a blank
line before the banner.  When SEPARATOR-AFTER is non-nil, append
a separator line after LINES.  When TRAILING-BLANK is non-nil,
insert a blank line after the banner."
  (when leading-blank
    (insert (propertize "\n" 'read-only t)))
  (dolist (line lines)
    (insert (propertize (concat line "\n")
                        'face face
                        'read-only t)))
  (when separator-after
    (insert (propertize (make-string 80 ?─)
                        'face 'monke-separator-face
                        'read-only t))
    (insert (propertize "\n" 'read-only t)))
  (when trailing-blank
    (insert (propertize "\n" 'read-only t))))

;;; Formatting helpers

(defun monke-ui--format-tool-output (output)
  "Format tool OUTPUT for display.
Truncates long output and adds indentation."
  (let* ((max-lines 20)
         (lines (split-string output "\n"))
         (truncated (if (> (length lines) max-lines)
                        (append (seq-take lines max-lines)
                                (list (format "... (%d more lines)"
                                              (- (length lines) max-lines))))
                      lines)))
    (concat "    "
            (mapconcat (lambda (line)
                         (concat "  " line))
                       truncated
                       "\n    ")
            "\n")))

;;; Markdown helpers

(defun monke-ui--render-markdown (text)
  "Render TEXT as markdown if `markdown-mode' is available.
Returns TEXT with any font-lock (face) properties applied."
  (if (and (require 'markdown-mode nil t)
           (fboundp 'markdown-mode))
      (with-temp-buffer
        (insert text)
        (markdown-mode)
        (font-lock-mode 1)
        (when (fboundp 'font-lock-ensure)
          (font-lock-ensure))
        ;; `buffer-substring' preserves text properties.
        (buffer-substring (point-min) (point-max)))
    text))

;;; Major mode

(defun monke-ui--in-input-area-p ()
  "Return non-nil when point is in the editable input area."
  (and monke-ui--input-start
       (>= (point) monke-ui--input-start)))

(defun monke-session-self-insert (n)
  "Insert the typed character in the input area.

When point is outside the editable input area, move it there
before inserting so that transcript content remains immutable."
  (interactive "p")
  (when (derived-mode-p 'monke-session-mode)
    (unless (monke-ui--in-input-area-p)
      (monke-ui-goto-input)))
  (self-insert-command n))

(defun monke-session-yank (arg)
  "Yank into the input area.

When point is outside the editable input area, move it there
before yanking so that transcript content remains immutable."
  (interactive "P")
  (when (derived-mode-p 'monke-session-mode)
    (unless (monke-ui--in-input-area-p)
      (monke-ui-goto-input)))
  (yank arg))

(defun monke-session-yank-pop (arg)
  "Cycle yanked text inside the input area."
  (interactive "p")
  (when (derived-mode-p 'monke-session-mode)
    (unless (monke-ui--in-input-area-p)
      (user-error "Yank-pop is only available in the input area")))
  (yank-pop arg))

(defun monke-ui-goto-input ()
  "Move point to the end of the editable input area."
  (interactive)
  (when (derived-mode-p 'monke-session-mode)
    (let ((pos (monke-ui--ensure-input-area)))
      (goto-char (max pos (point-max))))))

(defun monke-ui-input-text ()
  "Return the current contents of the input area as a string."
  (when-let ((bounds (monke-ui--input-bounds)))
    (buffer-substring-no-properties (car bounds) (cdr bounds))))

(defun monke-ui-clear-input ()
  "Clear the editable input area."
  (interactive)
  (when-let ((bounds (monke-ui--input-bounds)))
    (monke-ui--with-layout-unprotected
     (delete-region (car bounds) (cdr bounds)))))

(defun monke-ui-newline-or-goto-input ()
  "Insert a newline in the input area, or jump there from transcript."
  (interactive)
  (if (and monke-ui--input-start
           (>= (point) monke-ui--input-start))
      (newline)
    (monke-ui-goto-input)))

(defvar monke-session-mode-map
  (let ((map (make-sparse-keymap)))
    (define-key map (kbd "C-c C-c") 'monke-turn-send)
    (define-key map (kbd "C-c C-k") 'monke-cancel-turn)
    (define-key map (kbd "C-c C-l") 'monke-clear-session)
    (define-key map (kbd "C-c C-q") 'monke-ui-quit)
    (define-key map (kbd "C-c C-j") 'monke-ui-goto-input)
    (define-key map (kbd "RET") 'monke-ui-newline-or-goto-input)
    (define-key map [remap self-insert-command] #'monke-session-self-insert)
    (define-key map [remap yank] #'monke-session-yank)
    (define-key map [remap yank-pop] #'monke-session-yank-pop)
    map)
  "Keymap for `monke-session-mode'.")

(define-derived-mode monke-session-mode text-mode "Monke"
  "Major mode for Monke session buffers.

\\{monke-session-mode-map}"
  (setq-local buffer-read-only nil)
  (setq-local truncate-lines nil)
  (setq-local word-wrap t))

(defvar monke-session-hide-view-function nil
  "Optional function used by `monke-ui-quit' to hide the current view.

When non-nil, it is called with one argument SESSION and should
return non-nil when it has fully handled hiding the view.  In
that case `monke-ui-quit' will not call `quit-window'.")

(defun monke-ui-quit ()
  "Quit the current Monke session view.

When a custom view hide function is installed via
`monke-session-hide-view-function', delegate to it to hide the
current session view (for example a posframe-backed panel)
without closing the underlying session.  Otherwise, fall back to
`quit-window'."
  (interactive)
  (let ((session (and (boundp 'monke-ui--session) monke-ui--session)))
    (if (and session
             monke-session-hide-view-function
             (funcall monke-session-hide-view-function session))
        nil
      (quit-window))))

(defun monke-ui-refresh ()
  "Refresh the current session buffer."
  (interactive)
  (when (and (boundp 'monke-ui--session) monke-ui--session)
    (message "Session buffer refreshed")))

;;; Session event handlers

(defun monke-ui--on-turn-completed (session turn stop-reason meta)
  "Default UI handler for completed turns.

SESSION is the `monke-session' instance.  TURN is the completed
turn object.  STOP-REASON is a symbol describing why the turn
stopped, and META is the `_meta' field from the response, or nil."
  (when-let ((buffer (oref session buffer)))
    ;; If the server provided detailed error information in the
    ;; response metadata, render it explicitly so that users can see
    ;; the cause (e.g. invalid API key) instead of only a stop reason.
    (when meta
      (when-let ((msg (monke-session--format-meta-error meta)))
        (monke-ui-render-error buffer msg)))
    (monke-ui-render-turn-end buffer stop-reason)))

(defun monke-ui--on-turn-error (session _turn message _err)
  "Default UI handler for turns that fail or are cancelled with an error."
  (when-let ((buffer (oref session buffer)))
    (monke-ui-render-error buffer (format "Turn failed: %s" message))))

(defun monke-ui--on-assistant-text (session _turn full-text _meta)
  "Default UI handler for assistant text updates.

FULL-TEXT is the accumulated assistant text for the current turn."
  (when-let ((buffer (oref session buffer)))
    (monke-ui-render-assistant-message buffer full-text)))

(defun monke-ui--on-tool-call (session _turn tool-call _update)
  "Default UI handler for new tool calls."
  (when-let ((buffer (oref session buffer)))
    (monke-ui-render-tool-call buffer tool-call)))

(defun monke-ui--on-tool-update (session _turn tool-call _update)
  "Default UI handler for tool call updates."
  (when-let ((buffer (oref session buffer)))
    (monke-ui-update-tool-call buffer tool-call)))

;; Register default handlers for session events.
(add-hook 'monke-session-turn-completed-hook #'monke-ui--on-turn-completed)
(add-hook 'monke-session-turn-error-hook #'monke-ui--on-turn-error)
(add-hook 'monke-session-assistant-text-hook #'monke-ui--on-assistant-text)
(add-hook 'monke-session-tool-call-hook #'monke-ui--on-tool-call)
(add-hook 'monke-session-tool-update-hook #'monke-ui--on-tool-update)

;;; Display utilities

(defun monke-ui-show-session (session)
  "Display the transcript buffer for SESSION in a window."
  (let ((buffer (monke-ui-get-or-create-buffer session)))
    (monke-ui-show-buffer buffer)))

(defun monke-ui-show-buffer (buffer)
  "Display BUFFER in a window."
  (pop-to-buffer buffer))

(defun monke-ui-get-session-from-buffer (buffer)
  "Get the monke-session associated with BUFFER."
  (with-current-buffer buffer
    (when (boundp 'monke-ui--session)
      monke-ui--session)))

(provide 'monke-ui)
;;; monke-ui.el ends here
