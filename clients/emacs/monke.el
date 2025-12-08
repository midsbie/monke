;;; monke.el --- Emacs client for Monke Agent Client Protocol -*- lexical-binding: t; -*-

;; Copyright (C) 2025

;; Author: Miguel Guedes <miguel.a.guedes@gmail.com>
;; Keywords: tools, ai, agent
;; Version: 0.1.0
;; Package-Requires: ((emacs "27.1") (jsonrpc "1.0.14"))

;;; Commentary:

;; Emacs client for the Monke Agent Client Protocol (ACP).
;; Provides an interface to interact with AI agents over ACP.
;;
;; Usage:
;;   M-x monke-start-server
;;   Start the Monke daemon.
;;
;;   M-x monke-stop-server
;;   Stop the daemon and close all sessions.
;;
;;   M-x monke-prompt
;;   Prompt for a short instruction string and send it to the project
;;   session for the current buffer's project.
;;
;;   M-x monke-prompt-region
;;   Prompt for optional instructions and send them together with the
;;   active region (as a markdown snippet) to the project session.
;;
;;   M-x monke-session-open
;;   Open or reuse the session for the current project and focus the
;;   input area.
;;
;;   M-x monke-close-session
;;   Close the session for the current context.
;;
;;   M-x monke-insert-region-snippet
;;   Insert the active region as a markdown snippet into the project
;;   session's input area without starting a turn.

;;; Code:

(require 'jsonrpc-ndjson)
(require 'monke-connection)
(require 'monke-session)
(require 'monke-ui)
(require 'monke-auth)
(require 'monke-diagnostics)
(require 'cl-lib)
(require 'xref)

(declare-function monke-ui-get-session-from-buffer "monke-ui")

;;; Configuration

(defgroup monke nil
  "Emacs client for Monke Agent Client Protocol."
  :group 'tools
  :prefix "monke-")

(defcustom monke-server-command '("monke" "daemon")
  "Command (program and args) used to start the Monke daemon.

This is a list of strings, where the first element is the program
name and the remaining elements are its arguments.  For example:

  (\"monke\" \"daemon\")
  (\"monke\" \"--log=/tmp/monke.log\" \"daemon\")
  (\"go\" \"run\" \"./cmd/monke\" \"--log=/tmp/monke.log\" \"daemon\")

The process is started via `make-process' using this command."
  :type '(repeat string)
  :group 'monke)

(defcustom monke-prompts-dir nil
  "Custom prompts directory. If nil, uses embedded prompts."
  :type '(choice (const :tag "Use embedded prompts" nil)
                 (directory :tag "Prompts directory"))
  :group 'monke)

(defcustom monke-request-timeout (* 30 60)
  "Timeout in seconds for ACP requests such as `session/prompt`.

If nil, use the default from `jsonrpc-default-request-timeout'."
  :type '(choice (const :tag "Use jsonrpc default" nil)
                 (integer :tag "Seconds"))
  :group 'monke)

(defcustom monke-prompt-function #'monke-prompt-minibuffer
  "Function used to prompt the user for a short string.

The function is called with one argument PROMPT and should return
either a string or nil when the prompt was cancelled.  This is
intended for small, synchronous prompts that gather additional
input before starting a turn or performing an action."
  :type 'function
  :group 'monke)

(defcustom monke-max-definitions-for-symbol 5
  "Maximum number of definitions to include when explaining a symbol.

When using `monke-explain-symbol-at-point', this limits how many
definition snippets are included in the context sent to the
agent.  This is a soft upper bound; fewer definitions may be
returned when the backend has less information."
  :type 'integer
  :group 'monke)

;;; Keybindings

(defvar monke-command-map
  (let ((map (make-sparse-keymap)))
    (define-key map "o" #'monke-session-open)
    (define-key map "p" #'monke-prompt)
    (define-key map "r" #'monke-prompt-region)
    (define-key map "i" #'monke-insert-region-snippet)
    (define-key map (kbd "C-e") #'monke-explain-region)
    (define-key map (kbd "C-r") #'monke-refactor-region)
    (define-key map (kbd "C-t") #'monke-generate-tests-for-region)
    (define-key map "x" #'monke-explain-symbol-at-point)
    (define-key map "L" #'monke-list-sessions)
    (define-key map "v" #'monke-toggle-session-view)
    (define-key map "V" #'monke-toggle-recent-session)
    (define-key map "e" #'monke-explain-diagnostics)
    (define-key map "f" #'monke-fix-diagnostics)
    (define-key map "k" #'monke-close-project-sessions)
    (define-key map "s" #'monke-start-server)
    (define-key map "S" #'monke-stop-server)
    (define-key map "R" #'monke-restart-server)
    (define-key map "?" #'monke-status)
    map)
  "Keymap for Monke global commands.")

(defun monke--set-keymap-prefix (symbol value)
  "Setter for `monke-keymap-prefix'.  Unbind old prefix, bind new one."
  (when (boundp symbol)
    (let ((old (default-value symbol)))
      (when old
        (define-key global-map old nil))))
  (set-default symbol value)
  (when value
    (define-key global-map value monke-command-map)))

(defcustom monke-keymap-prefix nil
  "Prefix key for Monke global commands.

When non-nil, this key sequence is bound in `global-map' to
`monke-command-map'.  Setting this option will overwrite any existing
global binding for that prefix; setting it back to nil leaves the prefix
unbound.

Recommended: (kbd \"C-x m\")
Example use: (customize-set-variable 'monke-keymap-prefix (kbd \"C-x m\"))"
  :type '(choice (const :tag "No global binding" nil)
                 (key-sequence :tag "Key sequence"))
  :set #'monke--set-keymap-prefix
  :group 'monke)

;;; Internal state

(defvar monke--connection nil
  "Current ACP connection to the monke daemon.")

(defvar monke--last-session nil
  "Most recently displayed `monke-session', or nil.

This is updated when sessions are shown via
`monke--ensure-session-visible' and can be used by commands that
toggle or revisit the last viewed session, regardless of the
current project.")

(defvar monke-session-display-function #'monke-ui-show-session
  "Function used to display a session transcript.

Called with one argument SESSION.  This can be overridden (for
example by `monke-posframe.el') to provide alternative display
backends such as posframe.")

(defmacro monke-with-visible-session-buffer (session &rest body)
  "Ensure SESSION's transcript is visible and run BODY there.

This helper centralizes the pattern of resolving a session's
transcript buffer, displaying it via `monke-session-display-function'
when appropriate, and then evaluating BODY with that buffer current."
  (declare (indent 1) (debug t))
  `(let ((buffer (monke--ensure-session-visible ,session)))
     (with-current-buffer buffer
       ,@body)))

;;; Prompt helpers

(defun monke-prompt-minibuffer (prompt)
  "Prompt the user in the minibuffer with PROMPT and return a string.

Returns nil when the user cancels the prompt with `C-g'."
  (condition-case nil
      (read-string prompt)
    (quit nil)))

;;; Internal helpers

(defconst monke--no-connection-message
  "No active connection. Use `monke-start-server' first"
  "Standard user-facing message for missing ACP connection.")

(defun monke--require-connection ()
  "Ensure there is an active ACP connection."
  (unless monke--connection
    (user-error "%s" monke--no-connection-message)))

(defmacro monke--with-connection (&rest body)
  "Run BODY only when there is an active ACP connection.

If there is no active connection, display a helpful status message
instead of signaling an error."
  (declare (indent 0) (debug t))
  `(if monke--connection
       (progn ,@body)
     (message "%s" monke--no-connection-message)))

(defun monke--current-project-root ()
  "Return canonical project root for the current buffer."
  (monke-session--project-root-from-directory default-directory))

(defun monke--current-file-path ()
  "Return absolute file path for the current buffer, or nil."
  (when buffer-file-name
    (expand-file-name buffer-file-name)))

(defun monke--project-path-label (project-root file-path)
  "Return a display path for FILE-PATH with respect to PROJECT-ROOT.

When FILE-PATH is inside PROJECT-ROOT, return a relative path.
Otherwise, return the absolute FILE-PATH.  Both PROJECT-ROOT and
FILE-PATH are canonicalised via `expand-file-name' before the
containment check."
  (let* ((root (and project-root (expand-file-name project-root)))
         (abs (and file-path (expand-file-name file-path))))
    (cond
     ((or (null abs) (string-empty-p abs))
      (or abs ""))
     ((and root (file-in-directory-p abs root))
      (file-relative-name abs root))
     (t
      abs))))

(defun monke--ensure-session-visible (session)
  "Ensure SESSION's transcript is visible and return its buffer."
  (let ((buffer (monke-ui-get-or-create-buffer session)))
    ;; Only (re)display the session if we are not already inside its
    ;; transcript buffer.  Calling the display function (which may use
    ;; posframe) while already focused on a posframe-backed session can
    ;; confuse the underlying frame parenting logic and is unnecessary.
    (unless (eq (current-buffer) buffer)
      (funcall monke-session-display-function session))
    (setq monke--last-session session)
    buffer))

(defun monke--session-for-current-context ()
  "Return the monke-session for the current context, or nil.

When called from a session buffer, return its session.  Otherwise,
resolve the current project root and return the project session for
that root, if any."
  (or (monke-ui-get-session-from-buffer (current-buffer))
      (let ((project-root (monke--current-project-root)))
        (monke-session-get-project-session project-root))))

(defun monke--send-prompt (session text)
  "Render TEXT and start a turn in SESSION."
  (let ((buffer (monke--ensure-session-visible session)))
    (monke-ui-render-user-message buffer text)
    (condition-case err
        (progn
          (monke-session-start-turn
           session
           text
           (lambda (stop-reason)
             (message "Turn completed: %s" stop-reason)))
          (message "Prompt sent..."))
      (error
       (user-error "%s" (error-message-string err))))))

(defun monke--diagnostics-command (kind)
  "Internal helper to run a diagnostics command of KIND.

KIND is one of the symbols `explain' or `fix'.  This inspects
diagnostics for the current buffer and sends an appropriate prompt
to the project session.

In the future, if users need to customise the wording of these
prompts, this helper can delegate the instruction string to a
dedicated hook or function such as
`monke-diagnostics-instruction-function'.  For now the instructions
are intentionally fixed to keep behaviour simple and predictable."
  (monke--require-connection)
  (let* ((buffer (current-buffer))
         (diags (monke-diagnostics-for-buffer buffer)))
    (when (or (null diags)
              (null (car-safe diags)))
      (user-error "No diagnostics available for current buffer"))
    (let* ((project-root (monke--current-project-root))
           (cwd project-root)
           (session (monke-session-ensure-project-session
                     monke--connection project-root cwd))
           (report (monke-diagnostics-report-string buffer diags))
           (instruction
            (pcase kind
              ('explain
               "Explain these diagnostics and how to resolve them. Focus on root causes and concrete changes.")
              ('fix
               "Propose code changes to fix these diagnostics. Suggest clear code edits or diffs for the affected locations.")
              (_
               (error "Unknown diagnostics command kind: %S" kind))))
           (prompt (concat report "\n\n" instruction)))
      (monke--send-prompt session prompt))))

(defun monke--build-region-snippet (project-root file-path beg end text)
  "Build a markdown snippet for region TEXT from FILE-PATH.
PROJECT-ROOT is used to compute a relative path.  BEG and END are
the region bounds in the source buffer."
  (let* ((rel-path (monke--project-path-label project-root file-path))
         (start-line (line-number-at-pos beg))
         (end-line (line-number-at-pos end))
         (line-label (if (= start-line end-line)
                         (format "line %d" start-line)
                       (format "lines %d-%d" start-line end-line)))
         (ext (file-name-extension rel-path))
         ;; FIXME: using file extension as the "language" is wrong; must map
         ;; extensions to languages intelligently. e.g. ".h" could be C, C++;
         ;; ".el" should be Elisp.
         (lang (or ext "")))
    (concat
     (format "File: %s (%s)\n\n" rel-path line-label)
     (format "```%s\n" lang)
     text
     "```")))

(defun monke--local-snippet-around-point (project-root)
  "Return a small region snippet around point within PROJECT-ROOT.

The snippet spans from the beginning of the current line to a few
lines below and uses `monke--build-region-snippet' for formatting."
  (let* ((file (monke--current-file-path))
         (beg (save-excursion
                (line-beginning-position)))
         (end (save-excursion
                (forward-line 5)
                (point)))
         (text (buffer-substring-no-properties beg end)))
    (monke--build-region-snippet project-root file beg end text)))

(defun monke--region-command (kind beg end)
  "Internal helper to run a region-based command of KIND from BEG to END.

KIND is one of the symbols `explain', `refactor', or `tests'.  This
builds a markdown snippet for the region and sends a prompt to the
project session with fixed, task-specific instructions."
  (unless (use-region-p)
    (user-error "No active region"))
  (monke--require-connection)
  (let* ((file (monke--current-file-path))
         (project-root (monke--current-project-root))
         (cwd project-root)
         (session (monke-session-ensure-project-session
                   monke--connection project-root cwd))
         (region-text (buffer-substring-no-properties beg end))
         (snippet (monke--build-region-snippet
                   project-root file beg end region-text))
         (instruction
          (pcase kind
            ('explain
             "Explain what this code does, including any important edge cases or invariants.")
            ('refactor
             "Refactor and improve this code while preserving behaviour. Focus on clarity, idiomatic style, and small, safe changes.")
            ('tests
             "Propose a set of focused, high-value tests for this code. Prefer table-driven tests where appropriate.")
            (_
             (error "Unknown region command kind: %S" kind))))
         (prompt (concat (string-trim-right snippet)
                         "\n\n"
                         instruction)))
    (monke--send-prompt session prompt)))

(defun monke--snippet-for-xref-item (project-root xref-item)
  "Return a region snippet for XREF-ITEM within PROJECT-ROOT, or nil.

This helper resolves XREF-ITEM's location into a buffer/position,
extracts a small region around it, and formats it using
`monke--build-region-snippet'.  When no usable buffer or file can
be found, return nil."
  (let* ((loc (xref-item-location xref-item))
         (marker (and (fboundp 'xref-location-marker)
                      (xref-location-marker loc))))
    (when (and marker (marker-buffer marker))
      (with-current-buffer (marker-buffer marker)
        (when buffer-file-name
          (let* ((file buffer-file-name)
                 (beg (save-excursion
                        (goto-char marker)
                        (line-beginning-position)))
                 (end (save-excursion
                        (goto-char marker)
                        (forward-line 5)
                        (point)))
                 (text (buffer-substring-no-properties beg end)))
            (monke--build-region-snippet project-root file beg end text)))))))

(defun monke--collect-def-snippets (project-root backend id)
  "Collect definition snippets for identifier ID via BACKEND.

Returns a list of region snippets built with
`monke--snippet-for-xref-item', limited by
`monke-max-definitions-for-symbol'."
  (let ((defs (ignore-errors (xref-backend-definitions backend id)))
        (snippets nil)
        (count 0))
    (dolist (xref defs)
      (when (< count monke-max-definitions-for-symbol)
        (when-let ((snippet (monke--snippet-for-xref-item project-root xref)))
          (push snippet snippets)
          (setq count (1+ count)))))
    (nreverse snippets)))

(defun monke--collect-ref-snippets (project-root backend id max-refs)
  "Collect up to MAX-REFS reference snippets for ID via BACKEND.

Returns a list of region snippets built with
`monke--snippet-for-xref-item'."
  (let ((refs (ignore-errors (xref-backend-references backend id)))
        (snippets nil)
        (count 0))
    (dolist (xref refs)
      (when (< count max-refs)
        (when-let ((snippet (monke--snippet-for-xref-item project-root xref)))
          (push snippet snippets)
          (setq count (1+ count)))))
    (nreverse snippets)))

(defun monke--get-context-for-symbol-at-point (project-root symbol-label)
  "Build a context string for the symbol at point within PROJECT-ROOT.

SYMBOL-LABEL is used only for display in the header.  The actual
identifier comes from the active Xref backend at point.

When Xref can provide definitions, include small snippets for a
few of them.  When no definitions are available but references
are, include a local snippet around point together with a handful
of reference snippets.  As a final fallback, use only a short
local snippet around the current line."
  (let ((header (format "Symbol: %s\n\n" symbol-label))
        def-snippets
        ref-snippets)
    (let* ((backend (ignore-errors (xref-find-backend)))
           (id (and backend
                    (ignore-errors
                      (xref-backend-identifier-at-point backend)))))
      (when (and backend id)
        ;; Definitions first.
        (setq def-snippets
              (monke--collect-def-snippets project-root backend id))
        ;; If no definitions, try references and combine with a local
        ;; snippet so the symbol-at-point context is always included.
        (when (null def-snippets)
          (setq ref-snippets
                (monke--collect-ref-snippets project-root backend id 5))))
      (cond
       (def-snippets
        (concat header (mapconcat #'identity def-snippets "\n\n")))
       (ref-snippets
        (let* ((local-snippet (monke--local-snippet-around-point project-root))
               (all (cons local-snippet ref-snippets)))
          (concat header (mapconcat #'identity all "\n\n"))))
       (t
        (let ((snippet (monke--local-snippet-around-point project-root)))
          (setq header (format "Symbol: %s (local context)\n\n" symbol-label))
          (concat header snippet)))))))

;;; Public API - Server lifecycle

;;;###autoload
(defun monke-start-server ()
  "Start the monke daemon and establish ACP connection."
  (interactive)
  (when monke--connection
    (error "Connection already active. Use `monke-stop-server' first"))

  (setq monke--connection (monke-connection-start))
  (message "Monke server started successfully"))

;;;###autoload
(defun monke-stop-server ()
  "Stop the monke daemon and close connection."
  (interactive)
  (if (not monke--connection)
      (message "No active connection to stop")
    ;; Close all known sessions.
    (maphash (lambda (_id session)
               (ignore-errors
                 (monke-session-close session)))
             monke-session--registry)
    (monke-connection-stop monke--connection)
    (setq monke--connection nil)
    (message "Monke server stopped")))

;;;###autoload
(defun monke-restart-server ()
  "Restart the monke daemon."
  (interactive)
  (when monke--connection
    (monke-stop-server)
    (sleep-for 0.2))
  (monke-start-server))

;;; Public API - Session management

;;;###autoload
(defun monke-close-session ()
  "Close the current ACP session."
  (interactive)
  (let ((session (monke--session-for-current-context)))
    (unless session
      (user-error "No active session in current context"))
    (monke-session-close session)
    (message "Session closed: %s" (oref session id))))

;;;###autoload
(defun monke-close-project-sessions ()
  "Close all Monke sessions for the current project.

Determine the project root from `default-directory' and close any
sessions associated with that project.  With the current model
there is at most one session per project, but this command remains
valid if multi-session support is added later."
  (interactive)
  (let* ((project-root (monke--current-project-root))
         (existing (monke-session-get-project-session project-root)))
    (if (not existing)
        (message "No Monke sessions for current project")
      (monke-session--close-all-sessions-for-project project-root)
      (message "Closed Monke sessions for project: %s" project-root))))

;;;###autoload
(defun monke-toggle-session-view ()
  "Toggle visibility of the current context's Monke session.

When the session transcript buffer is visible in any window, hide
those windows.  Otherwise, display the session using
`monke-session-display-function' and focus its input area."
  (interactive)
  (let ((session (monke--session-for-current-context)))
    (unless session
      (user-error "No active session in current context"))
    (let* ((buffer (or (oref session buffer)
                       (monke-ui-get-or-create-buffer session)))
           (windows (and buffer (get-buffer-window-list buffer nil t))))
      (if windows
          ;; When this is the sole ordinary window on the frame,
          ;; avoid deleting it and simply bury the session buffer so
          ;; that the previous buffer becomes visible instead.
          (if (and (= (length windows) 1)
                   (one-window-p t))
              (bury-buffer buffer)
            (dolist (win windows)
              (when (window-live-p win)
                (delete-window win))))
        (monke-with-visible-session-buffer session
          (monke-ui-goto-input))))))

;;;###autoload
(defun monke-toggle-recent-session ()
  "Toggle visibility of the most recently viewed Monke session.

This command uses `monke--last-session' to find the last session
whose transcript was displayed.  When that session's buffer is
visible, hide its windows; otherwise, display the session and
focus its input area."
  (interactive)
  (let ((session monke--last-session))
    (unless (and session
                 (eieio-object-p session)
                 (object-of-class-p session 'monke-session)
                 (not (oref session closed)))
      (user-error "No recent Monke session to toggle"))
    (let* ((buffer (or (oref session buffer)
                       (monke-ui-get-or-create-buffer session)))
           (windows (and buffer (get-buffer-window-list buffer nil t))))
      (if windows
          (if (and (= (length windows) 1)
                   (one-window-p t))
              (bury-buffer buffer)
            (dolist (win windows)
              (when (window-live-p win)
                (delete-window win))))
        (monke-with-visible-session-buffer session
          (monke-ui-goto-input))))))

;;;###autoload
(defun monke-list-sessions ()
  "List active Monke sessions and open one.

This command inspects the global project/session registry and
offers completion over active sessions.  Selecting a session
displays its transcript using `monke-session-display-function'
and focuses its input area."
  (interactive)
  (let (choices)
    (cl-loop
     for project-root being the hash-keys of monke-session--project-state
     for state = (gethash project-root monke-session--project-state)
     do (let ((sessions (plist-get state :sessions)))
          (dolist (session sessions)
            (when (and session
                       (eieio-object-p session)
                       (object-of-class-p session 'monke-session)
                       (not (oref session closed)))
              (let* ((id (oref session id))
                     (label (format "%s  (id: %s)" project-root id)))
                (push (cons label session) choices))))))
    (setq choices (nreverse choices))
    (if (null choices)
        (message "No active Monke sessions")
      (let* ((names (mapcar #'car choices))
             (selection (completing-read "Monke sessions: " names nil t))
             (session (cdr (assoc selection choices))))
        (unless session
          (user-error "No session for selection"))
        (monke-with-visible-session-buffer session
          (monke-ui-goto-input))
        (setq monke--last-session session)))))

;;;###autoload
(defun monke-clear-session ()
  "Clear the current session transcript and restart the session.

This closes the current ACP session, then immediately creates a
fresh session for the same project context and shows its transcript
buffer in the same window layout."
  (interactive)
  (let* ((session (monke--session-for-current-context)))
    (unless session
      (user-error "No active session in current context"))
    (let* ((project-root (oref session project-root))
           (cwd (oref session cwd))
           (old-buffer (oref session buffer))
           (windows (and old-buffer
                         (get-buffer-window-list old-buffer nil t))))
      ;; Close the existing session, including its remote ACP state and local
      ;; transcript buffer, using the normal lifecycle hooks.
      (monke-session-close session)

      ;; Ensure we have a live connection again if it was stopped.
      (unless monke--connection
        (setq monke--connection (monke-connection-start)))
      (let* ((new-session
              (monke-session-ensure-project-session
               monke--connection
               project-root
               cwd))
             (new-buffer (monke-ui-get-or-create-buffer new-session)))
        ;; Insert a small banner so the user understands that the
        ;; transcript was intentionally cleared and restarted.
        (monke-ui-render-system-message
         new-buffer
         "Session restarted. Previous conversation was cleared.")
        ;; Preserve window layout: replace the old buffer with the new one in
        ;; any windows that previously displayed it. If none, just show the
        ;; new session normally.
        (if (and windows new-buffer)
            (dolist (win windows)
              (when (window-live-p win)
                (set-window-buffer win new-buffer)))
          (funcall monke-session-display-function new-session))
        (message "Session restarted: %s" (oref new-session id))))))

;;; Public API - Turn execution

;;;###autoload
(defun monke-prompt (&optional prompt)
  "Prompt for a short instruction and send it to the project session.

Resolves the project session for the current buffer's project,
prompts the user using `monke-prompt-function', and starts a new
turn with the entered text.  When the user cancels the prompt,
do nothing."
  (interactive)
  (monke--require-connection)
  (let* ((project-root (monke--current-project-root))
         (cwd project-root)
         (session (monke-session-ensure-project-session
                   monke--connection project-root cwd))
         (prompt (or prompt "Prompt: "))
         (text (funcall monke-prompt-function prompt)))
    (cond
     ((null text)
      (message "Monke prompt cancelled"))
     ((string-empty-p (string-trim text))
      (user-error "Prompt is empty"))
     (t
      (monke--send-prompt session text)))))

;;;###autoload
(defun monke-explain-region (beg end)
  "Explain the code in the active region from BEG to END.

Builds a markdown snippet for the region and sends a prompt to the
project session asking the agent to explain what the code does,
including any important edge cases or invariants."
  (interactive "r")
  (monke--region-command 'explain beg end))

;;;###autoload
(defun monke-refactor-region (beg end)
  "Refactor the code in the active region from BEG to END.

Builds a markdown snippet for the region and sends a prompt to the
project session asking the agent to refactor and improve the code
while preserving behaviour."
  (interactive "r")
  (monke--region-command 'refactor beg end))

;;;###autoload
(defun monke-generate-tests-for-region (beg end)
  "Generate test ideas for the active region from BEG to END.

Builds a markdown snippet for the region and sends a prompt to the
project session asking the agent to propose focused, high-value
tests for the code."
  (interactive "r")
  (monke--region-command 'tests beg end))

;;;###autoload
(defun monke-explain-diagnostics ()
  "Explain diagnostics for the current buffer in the project session.

This command collects diagnostics for the current buffer, preferring
Flymake when available and falling back to Flycheck, formats them
into a concise report, and sends a prompt to the project session
asking the agent to explain the issues and how to resolve them."
  (interactive)
  (monke--diagnostics-command 'explain))

;;;###autoload
(defun monke-fix-diagnostics ()
  "Ask the agent to propose fixes for diagnostics in the current buffer.

This command collects diagnostics for the current buffer, preferring
Flymake when available and falling back to Flycheck, formats them
into a concise report, and sends a prompt to the project session
asking the agent to propose concrete code changes that address each
issue."
  (interactive)
  (monke--diagnostics-command 'fix))

;;;###autoload
(defun monke-explain-symbol-at-point ()
  "Explain the symbol at point using project context.

This command uses Xref, when available, to gather a few
definition snippets for the symbol at point and sends a prompt to
the project session asking the agent to explain what the symbol
represents in the project and how it is used.  When no Xref
backend or definitions are available, it falls back to a small
local code snippet around point."
  (interactive)
  (monke--require-connection)
  (let* ((symbol (thing-at-point 'symbol t)))
    (unless symbol
      (user-error "No symbol at point"))
    (let* ((project-root (monke--current-project-root))
           (cwd project-root)
           (session (monke-session-ensure-project-session
                     monke--connection project-root cwd))
           (context (monke--get-context-for-symbol-at-point
                     project-root symbol))
           (instruction
            "Explain what this symbol represents in this project, how it is defined, and how it is used."))
      (monke--send-prompt session (concat context "\n\n" instruction)))))

;;;###autoload
(defun monke-session-open ()
  "Open or create a session for the current context and focus its input.

Resolve the project root from `default-directory', ensure a session
for that project exists, display its transcript buffer, and move
point to the input area."
  (interactive)
  (monke--require-connection)
  (let* ((project-root (monke--current-project-root))
         (cwd project-root)
         (session (monke-session-ensure-project-session
                   monke--connection project-root cwd)))
    (monke-with-visible-session-buffer session
      (monke-ui-goto-input))))

;;;###autoload
(defun monke-insert-region-snippet (beg end)
  "Insert the active region as a snippet into the project session input area.

When called from a file-visiting buffer, ensure a project session
exists for the current project, display its transcript, and insert
the region as a markdown snippet at the end of the input area so
that it can be edited before sending.  When there is no active
region or the current buffer is not visiting a file, signal an
error.  This does not start a new turn; use `monke-turn-send' to
send the accumulated input."
  (interactive "r")
  (unless (use-region-p)
    (user-error "No active region"))
  (monke--require-connection)
  (let* ((file (monke--current-file-path))
         (project-root (monke--current-project-root))
         (cwd project-root)
         (session (monke-session-ensure-project-session
                   monke--connection project-root cwd))
         (region-text (buffer-substring-no-properties beg end))
         (snippet (monke--build-region-snippet
                   project-root file beg end region-text)))
    (let ((buffer (monke-ui-get-or-create-buffer session)))
      (with-current-buffer buffer
        (monke-ui-goto-input)
        ;; Ensure the snippet starts on its own line when the user has already
        ;; typed inline instructions.
        (unless (bolp)
          (insert "\n"))
        (insert snippet)
        (message "Region snippet inserted into input area")))))

;;;###autoload
(defun monke-prompt-region (beg end &optional prompt)
  "Prompt for instructions and send them with region from BEG to END.

Builds a markdown snippet for the active region, prompts the user
using `monke-prompt-function' with PROMPT (or a default prompt
string when PROMPT is nil), and sends a combined message to the
project session for the current buffer's project.

When the user cancels the prompt, do nothing.  When the user
submits an empty instruction string, only the region snippet is
sent."
  (interactive "r")
  (unless (use-region-p)
    (user-error "No active region"))
  (monke--require-connection)
  (let* ((file (monke--current-file-path))
         (project-root (monke--current-project-root))
         (cwd project-root)
         (session (monke-session-ensure-project-session
                   monke--connection project-root cwd))
         (region-text (buffer-substring-no-properties beg end))
         (snippet (monke--build-region-snippet
                   project-root file beg end region-text))
         (prompt (or prompt "Prompt for region: "))
         (instructions (funcall monke-prompt-function prompt)))
    (cond
     ((null instructions)
      (message "Monke region prompt cancelled"))
     (t
      (let* ((tsnippet (string-trim-right snippet))
             (tinstr (string-trim instructions)))
        (monke--send-prompt session (if (string-empty-p tinstr)
                                        tsnippet
                                      (concat tsnippet "\n\n" tinstr))))))))

;;;###autoload
(defun monke-turn-send ()
  "Send the current input area as a new turn in the active session.

This command reads the editable input area at the bottom of the
session transcript, appends it as a user message, and starts a new
turn.  It can be invoked from a session buffer or any buffer in the
same project."
  (interactive)
  (monke--require-connection)
  (let* ((session (monke--session-for-current-context)))
    (unless session
      (user-error "No active session in current context"))
    (let* ((buffer (monke-ui-get-or-create-buffer session))
           (raw-text (with-current-buffer buffer
                       (monke-ui-input-text)))
           (text (and raw-text (string-trim raw-text))))
      (when (or (null text) (string-empty-p text))
        (user-error "Prompt is empty"))
      (monke--send-prompt session text)
      (with-current-buffer buffer
        (monke-ui-clear-input)))))

;;;###autoload
(defun monke-cancel-turn ()
  "Cancel the currently active turn."
  (interactive)
  (let* ((session (monke--session-for-current-context))
         (turn (and session (oref session active-turn))))
    (unless session
      (user-error "No active session in current context"))
    (if turn
        (progn
          (monke-turn-cancel turn)
          (message "Turn cancelled"))
      (message "No active turn"))))

;;; Status and inspection

;;;###autoload
(defun monke-status ()
  "Display the current connection and session status."
  (interactive)
  (monke--with-connection
    (let* ((proto (monke-connection-protocol-version monke--connection))
           (session (monke--session-for-current-context)))
      (if (not session)
          (message "Connected (protocol v%s), no session in current context" proto)
        (message "Connected (protocol v%s), session: %s (project: %s)"
                 proto
                 (oref session id)
                 (oref session project-root))))))

;;;###autoload
(defun monke-show-capabilities ()
  "Display server capabilities."
  (interactive)
  (monke--with-connection
    (let ((caps (monke-connection-capabilities monke--connection)))
      (if caps
          (message "Agent capabilities: %S" caps)
        (message "No capabilities reported")))))

;;; Diagnostics

;;;###autoload
(defun monke-show-stderr ()
  "Show the server stderr buffer."
  (interactive)
  (switch-to-buffer "*monke-stderr*"))

;;;###autoload
(defun monke-check-process ()
  "Check if the monke daemon process is running."
  (interactive)
  (monke--with-connection
    (let ((proc (jsonrpc--process monke--connection)))
      (if (process-live-p proc)
          (message "Process is running (PID: %s, status: %s)"
                   (process-id proc)
                   (process-status proc))
        (message "Process is NOT running (status: %s)"
                 (process-status proc))))))

(provide 'monke)
;;; monke.el ends here
