;;; monke-posframe.el --- Posframe display for Monke sessions -*- lexical-binding: t; -*-

;; Optional posframe-based UI for buffer-associated Monke sessions.
;;
;; This module is an extension on top of the core Monke client: it
;; registers itself as a display backend via
;; `monke-session-display-function' and hooks into session lifecycle
;; and view-hiding extension points.  The core session and UI code do
;; not depend on this module; loading `monke-posframe' is entirely
;; optional and can be done from user config.
;;
;; When enabled, it provides a best-effort display function that uses
;; posframe when available and enabled, and otherwise falls back to the
;; standard window-based UI.

;;; Code:

(require 'cl-lib)
(require 'monke-session)
(require 'monke-ui)

;; Forward declaration from monke-ui.el
(defvar monke-session-hide-view-function)

(declare-function monke-session-for-buffer "monke-session")

;; Posframe is an optional dependency.
(declare-function posframe-show "posframe")
;; Poshandler symbol used for positioning; declared here to keep the
;; byte-compiler quiet without requiring posframe eagerly.
(declare-function posframe-poshandler-window-bottom-center "posframe")

(defcustom monke-posframe-enabled nil
  "Whether to display buffer-associated sessions using posframe.

When non-nil and when the `posframe' library is available, buffer
sessions are shown in a child frame anchored to the source
buffer's window.  Project-global sessions continue to use normal
Emacs windows."
  :type 'boolean
  :group 'monke)

(defcustom monke-posframe-height-ratio 0.35
  "Fraction of the source window height used for the posframe.

The actual height is clamped between `monke-posframe-min-lines'
and `monke-posframe-max-lines'."
  :type 'number
  :group 'monke)

(defcustom monke-posframe-min-lines 6
  "Minimum number of lines for a Monke posframe."
  :type 'integer
  :group 'monke)

(defcustom monke-posframe-max-lines 20
  "Maximum number of lines for a Monke posframe."
  :type 'integer
  :group 'monke)

(defcustom monke-posframe-border-width 1
  "Border width for Monke posframe child frames."
  :type 'integer
  :group 'monke)

;;; Faces

(defface monke-posframe-background
  '((t :inherit default))
  "Face used for the posframe background."
  :group 'monke)

(defface monke-posframe-border
  '((t :inherit mode-line-inactive))
  "Face used for the posframe border."
  :group 'monke)

;;; Minor mode for source/transcript buffers

(defvar monke-posframe-source-mode-map
  (let ((map (make-sparse-keymap)))
    (define-key map (kbd "C-c C-p") #'monke-posframe-toggle)
    map)
  "Keymap for `monke-posframe-source-mode'.

This minor mode is enabled in Monke-managed buffers (source and
transcript) so that `monke-posframe-toggle' is available without
the core modes depending on posframe.")

(define-minor-mode monke-posframe-source-mode
  "Minor mode enabling posframe toggle keys in Monke-managed buffers."
  :lighter ""
  :keymap monke-posframe-source-mode-map)

;; When the minibuffer is activated (e.g. via `M-x` or other commands
;; that prompt the user), hide all active posframes so they do not
;; obscure the echo area or minibuffer.
(add-hook 'minibuffer-setup-hook #'monke-posframe-hide-all)

;; When the current buffer changes away from any Monke-managed source
;; or transcript buffer, hide active posframes so that panels do not
;; linger while working elsewhere.
(defun monke-posframe--buffer-in-posframe-context-p (buffer)
  "Return non-nil if BUFFER is associated with an active posframe.

This is the case when BUFFER is either the transcript buffer or
the origin buffer for a session that currently has a visible
posframe."
  (let ((found nil))
    (maphash
     (lambda (id _frame)
       (when-let ((session (monke-session--get id)))
         (let ((transcript (oref session buffer))
               (origin (and (slot-exists-p session 'origin-buffer)
                            (oref session origin-buffer))))
           (when (or (eq buffer transcript)
                     (eq buffer origin))
             (setq found t)))))
     monke-posframe--session-frames)
    found))

(defun monke-posframe--buffer-list-update ()
  "Hide posframes when current buffer leaves their context."
  (let ((buf (current-buffer)))
    (unless (monke-posframe--buffer-in-posframe-context-p buf)
      (monke-posframe-hide-all))))

(add-hook 'buffer-list-update-hook #'monke-posframe--buffer-list-update)

(defvar monke-posframe--session-frames (make-hash-table :test 'equal)
  "Map session ids to active posframe frame references, if any.")

(defvar monke-posframe--session-origins (make-hash-table :test 'equal)
  "Map session ids to origin windows for posframe focus restore.")

(defvar monke-posframe--session-user-hidden (make-hash-table :test 'equal)
  "Map session ids to non-nil when the user hid the posframe.

This suppresses automatic posframe display for that session until
explicitly toggled again.")

(defvar monke-posframe--last-active-session-id nil
  "Session id for the most recently focused posframe, if any.")

(defun monke-posframe--available-p ()
  "Return non-nil if posframe is available and enabled."
  (and monke-posframe-enabled
       (require 'posframe nil t)))

(defun monke-posframe--anchor-window (session)
  "Return the window to anchor SESSION's posframe to, or nil.

Prefers a window displaying the session's origin buffer (for
buffer-associated sessions).  Falls back to the selected window."
  (let* ((origin (and (slot-exists-p session 'origin-buffer)
                      (oref session origin-buffer)))
         (win (and origin (get-buffer-window origin))))
    (or win (selected-window))))

(defun monke-posframe--size-from-window (window)
  "Compute a sensible posframe height for WINDOW.

Returns a cons (WIDTH . HEIGHT) where WIDTH is the window's body
width and HEIGHT is a clamped number of lines based on
`monke-posframe-height-ratio'."
  (let* ((inset 4)
         (width (max 40 (- (window-body-width window) inset)))
         (h (floor (* monke-posframe-height-ratio
                      (max 1 (window-body-height window)))))
         (height (min monke-posframe-max-lines
                      (max monke-posframe-min-lines h))))
    (cons width height)))

(defun monke-posframe-hide-all (&optional cleanup)
  "Hide all active Monke posframes.

When optional CLEANUP is non-nil, also clear persistent visibility
state for each session, as in `monke-posframe-hide-session'."
  (let (ids)
    (maphash (lambda (id _frame)
               (push id ids))
             monke-posframe--session-frames)
    (dolist (id ids)
      ;; Look up the session object so we can delegate to the normal
      ;; hide primitive.  This relies on Monke's internal session
      ;; registry but keeps all posframe behavior inside this module.
      (when-let ((session (monke-session--get id)))
        (monke-posframe-hide-session session cleanup)))))

(defun monke-posframe--session-for-current-context ()
  "Return the session for the current buffer context, if any.

This uses `monke-session-for-buffer' to resolve the session that is
explicitly attached to the current buffer (session transcript buffer
or buffer-associated source buffer).  Callers such as
`monke-posframe-toggle' then restrict this to buffer-associated
sessions only.

When no explicit buffer attachment exists, this falls back to
resolving a buffer-associated session for the current file via the
project/file session registry.  This covers cases where a
buffer-associated session exists for a file but the buffer was
recreated and has not yet been re-registered as Monke-managed."
  (or (monke-session-for-buffer (current-buffer))
      (when buffer-file-name
        (let* ((project-root (monke-session--project-root-from-directory
                              default-directory))
               (file (expand-file-name buffer-file-name))
               (session (and project-root
                             (monke-session-get-buffer-session project-root file))))
          (when (and session (not (oref session closed)))
            ;; Attach this buffer for future lookups so that
            ;; `monke-session-for-buffer' can find it directly.
            (monke-session-register-managed-buffer session (current-buffer))
            session)))))

(defun monke-posframe--visible-p (session)
  "Return non-nil if SESSION currently has a visible posframe."
  (let* ((id (oref session id))
         (frame (gethash id monke-posframe--session-frames)))
    (and frame (frame-live-p frame))))

(defun monke-posframe--restore-origin-focus (session)
  "Restore input focus to SESSION's origin window, if still live."
  (let* ((id (oref session id))
         (origin (gethash id monke-posframe--session-origins)))
    (when (window-live-p origin)
      (select-frame-set-input-focus (window-frame origin))
      (select-window origin)
      t)))

(defun monke-posframe--origin-buffer-kill-hook ()
  "Hide any posframe associated with this buffer's Monke session.

Installed as a buffer-local `kill-buffer-hook` on origin buffers for
buffer-associated sessions so that posframes never outlive their source
buffers."
  (when (and (boundp 'monke-session--buffer-session)
             monke-session--buffer-session
             (object-of-class-p monke-session--buffer-session 'monke-session))
    (ignore-errors
      (monke-posframe-hide-session monke-session--buffer-session t))))

(defun monke-posframe-hide-session (session &optional cleanup)
  "Hide and delete any posframe associated with SESSION.

When optional CLEANUP is non-nil, also clear persistent visibility
state such as origin and user-hidden flags.

This only affects the visual child frame; the underlying session
remains active."
  (let* ((id (oref session id))
         (frame (gethash id monke-posframe--session-frames))
         (handled nil))
    (when (and frame (frame-live-p frame))
      (setq handled t)
      (ignore-errors
        (delete-frame frame))
      (remhash id monke-posframe--session-frames))
    (when cleanup
      (remhash id monke-posframe--session-origins)
      (remhash id monke-posframe--session-user-hidden))
    (when (and handled
               (equal monke-posframe--last-active-session-id id))
      (setq monke-posframe--last-active-session-id nil))
    handled))

(defun monke-posframe-show-session (session)
  "Display SESSION using a posframe when appropriate.

Buffer-associated sessions are shown in a child frame anchored to
the source buffer's window when `monke-posframe-enabled' is
non-nil and `posframe' is available.  All other sessions, or when
posframe is unavailable, fall back to `monke-ui-show-session'.

This function also captures input focus for the posframe so that
scrolling and navigation commands apply to the transcript while
it is visible."
  (if (and (monke-posframe--available-p)
           (eq (oref session kind) 'buffer-associated)
           (not (gethash (oref session id) monke-posframe--session-user-hidden)))
      (let* ((anchor-window (monke-posframe--anchor-window session))
             (buffer (monke-ui-get-or-create-buffer session))
             (buffer-point (with-current-buffer buffer (point)))
             (size (monke-posframe--size-from-window anchor-window))
             (width (car size))
             (height (cdr size))
             (origin (and (slot-exists-p session 'origin-buffer)
                          (oref session origin-buffer)))
             ;; Mirror the origin frame's cursor style so the posframe
             ;; uses the same cursor shape the user has configured.
             (cursor (frame-parameter (window-frame anchor-window) 'cursor-type)))
        ;; Remember origin window so we can restore focus when hiding.
        (puthash (oref session id) anchor-window monke-posframe--session-origins)
        ;; Ensure the toggle keybinding is available in both the origin
        ;; buffer and the transcript buffer.
        (with-current-buffer buffer
          (monke-posframe-source-mode 1))
        ;; Ensure the origin buffer hides the posframe when it is killed.
        (when (buffer-live-p origin)
          (with-current-buffer origin
            (monke-posframe-source-mode 1)
            (unless (memq #'monke-posframe--origin-buffer-kill-hook kill-buffer-hook)
              (add-hook 'kill-buffer-hook
                        #'monke-posframe--origin-buffer-kill-hook
                        nil t))))
        (let ((frame (posframe-show
                      buffer
                      :position (window-point anchor-window)
                      :poshandler #'posframe-poshandler-window-bottom-center
                      :background-color (or (face-background 'monke-posframe-background nil t)
                                            (face-background 'default nil t))
                      :border-width monke-posframe-border-width
                      :border-color (face-foreground 'monke-posframe-border nil t)
                      :cursor cursor
                      :respect-header-line t
                      :respect-mode-line t
                      :width width
                      :height height
                      :accept-focus t)))
          (puthash (oref session id) frame monke-posframe--session-frames)
          ;; Select the posframe's window/frame so that input goes there.
          (when-let ((posframe-window (get-buffer-window buffer t)))
            ;; Restore buffer point so that toggling the posframe
            ;; preserves the user's position within the transcript.
            (when (and (integerp buffer-point)
                       (>= buffer-point (point-min)))
              (with-selected-window posframe-window
                (goto-char (min buffer-point (point-max)))))
            (select-frame-set-input-focus (window-frame posframe-window))
            (select-window posframe-window))
          (setq monke-posframe--last-active-session-id (oref session id))
          frame))
    ;; Fallback to standard UI when posframe is unavailable, disabled,
    ;; or when the user has explicitly hidden the posframe for this
    ;; session.
    (monke-ui-show-session session)))

;;;###autoload
(defun monke-posframe-toggle ()
  "Toggle the Monke posframe for the current buffer/session.

When a buffer-associated session exists for the current context,
show its transcript in a posframe if hidden, or hide the posframe
and restore focus to the origin window if visible."
  (interactive)
  (unless monke-posframe-enabled
    (user-error "Posframe support is disabled; set `monke-posframe-enabled' to non-nil"))
  (unless (require 'posframe nil t)
    (user-error "Posframe library is not available; install `posframe' to use Monke posframes"))
  (let* ((buffer-session (monke-ui-get-session-from-buffer (current-buffer)))
         (session (or buffer-session
                      (monke-posframe--session-for-current-context))))
    (unless session
      (user-error "No buffer-associated Monke session for current context"))
    (when (oref session closed)
      (user-error "Session is closed"))
    (unless (eq (oref session kind) 'buffer-associated)
      (user-error "Posframe UI is only available for buffer-associated sessions"))
    (let* ((id (oref session id))
           (visible (monke-posframe--visible-p session)))
      (cond
       ;; In a session buffer, only allow hiding an already-visible posframe.
       ((and buffer-session visible)
        (let ((origin (gethash id monke-posframe--session-origins)))
          ;; User explicitly hid the panel: remember this so that
          ;; subsequent automatic displays fall back to the standard
          ;; window-based UI until toggled again.
          (puthash id t monke-posframe--session-user-hidden)
          (when (monke-posframe-hide-session session)
            (when (window-live-p origin)
              (select-frame-set-input-focus (window-frame origin))
              (select-window origin)))))
       (buffer-session
        (user-error "Posframe UI can only be shown from the source buffer"))
       (visible
        (let ((origin (gethash id monke-posframe--session-origins)))
          ;; User explicitly hid the panel: remember this so that
          ;; subsequent automatic displays fall back to the standard
          ;; window-based UI until toggled again.
          (puthash id t monke-posframe--session-user-hidden)
          (when (monke-posframe-hide-session session)
            (when (window-live-p origin)
              (select-frame-set-input-focus (window-frame origin))
              (select-window origin)))))
       (t
        ;; User explicitly wants the panel visible again; clear the
        ;; user-hidden flag and show the posframe.
        (remhash id monke-posframe--session-user-hidden)
        (monke-posframe-show-session session))))))

(defun monke-posframe--on-session-before-close (session)
  "Hide any posframe associated with SESSION before it is closed."
  (monke-posframe-hide-session session t))

(add-hook 'monke-session-before-close-hook #'monke-posframe--on-session-before-close)

(defun monke-posframe-hide-view (session)
  "Hide the posframe view for SESSION, if any.

This is used via `monke-session-hide-view-function' so that `q' in
session buffers simply hides the panel rather than closing the
underlying session."
  (monke-posframe-hide-session session))

(setq monke-session-hide-view-function #'monke-posframe-hide-view)

;; When Emacs regains focus (e.g. after ALT-TAB back from another
;; application), restore input focus to the most recently active
;; Monke posframe, if it is still visible.  This keeps the panel
;; feeling \"modal\" while it is up, without affecting initial
;; activation or explicit hides.
(defun monke-posframe--focus-in ()
  "Restore focus to the last active Monke posframe, if any."
  (when monke-posframe--last-active-session-id
    (let* ((id monke-posframe--last-active-session-id)
           (frame (and id (gethash id monke-posframe--session-frames))))
      (when (and frame (frame-live-p frame)
                 (not (eq (selected-frame) frame)))
        (select-frame-set-input-focus frame)))))

(when (boundp 'focus-in-hook)
  (add-hook 'focus-in-hook #'monke-posframe--focus-in))

;; If loaded after monke.el, install ourselves as the default display
;; function for sessions.  This is best-effort: if posframe is disabled
;; or unavailable, `monke-posframe-show-session' will delegate to
;; `monke-ui-show-session'.
(eval-after-load 'monke
  '(when (boundp 'monke-session-display-function)
     (setq monke-session-display-function #'monke-posframe-show-session)))

(provide 'monke-posframe)
;;; monke-posframe.el ends here
