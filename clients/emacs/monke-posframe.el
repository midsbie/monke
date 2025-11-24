;;; monke-posframe.el --- Posframe display for Monke sessions -*- lexical-binding: t; -*-

;; Optional posframe-based UI for buffer-associated Monke sessions.
;;
;; This module is intentionally separate from `monke-ui.el' to keep the
;; core buffer/markup logic independent of any particular display
;; mechanism.  It provides a best-effort display function that uses
;; posframe when available and enabled, and otherwise falls back to the
;; standard window-based UI.

;;; Code:

(require 'cl-lib)
(require 'monke-session)
(require 'monke-ui)

;; Posframe is an optional dependency.
(declare-function posframe-show "posframe")
(declare-function posframe-delete "posframe")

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

(defvar monke-posframe--session-frames (make-hash-table :test 'equal)
  "Map session ids to active posframe frame references, if any.")

(defvar monke-posframe--session-origins (make-hash-table :test 'equal)
  "Map session ids to origin windows for posframe focus restore.")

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
  (let* ((width (max 20 (window-body-width window)))
         (h (floor (* monke-posframe-height-ratio
                      (max 1 (window-body-height window)))))
         (height (min monke-posframe-max-lines
                      (max monke-posframe-min-lines h))))
    (cons width height)))

(defun monke-posframe-hide-session (session)
  "Hide and delete any posframe associated with SESSION.

This only affects the visual child frame; the underlying session
remains active."
  (when (monke-posframe--available-p)
    (let* ((id (oref session id))
           (buffer (oref session buffer)))
      (when (gethash id monke-posframe--session-frames)
        (ignore-errors
          (posframe-delete buffer))
        (remhash id monke-posframe--session-frames)
        (remhash id monke-posframe--session-origins)
        t))))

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
           (eq (oref session kind) 'buffer-associated))
      (let* ((anchor-window (monke-posframe--anchor-window session))
             (buffer (monke-ui-get-or-create-buffer session))
             (size (monke-posframe--size-from-window anchor-window))
             (width (car size))
             (height (cdr size)))
        ;; Remember origin window so we can restore focus when hiding.
        (puthash (oref session id) anchor-window monke-posframe--session-origins)
        (let ((frame (posframe-show
                      buffer
                      :position (window-point anchor-window)
                      :poshandler #'posframe-poshandler-window-bottom-center
                      :background-color (face-background 'default nil t)
                      :respect-header-line t
                      :respect-mode-line t
                      :internal-border-width 1
                      :width width
                      :height height
                      :accept-focus t)))
          (puthash (oref session id) frame monke-posframe--session-frames)
          ;; Select the posframe's window/frame so that input goes there.
          (when-let ((posframe-window (get-buffer-window buffer t)))
            (select-frame-set-input-focus (window-frame posframe-window))
            (select-window posframe-window))
          frame))
    ;; Fallback to standard UI.
    (monke-ui-show-session session)))

;; If loaded after monke.el, install ourselves as the default display
;; function for sessions.  This is best-effort: if posframe is disabled
;; or unavailable, `monke-posframe-show-session' will delegate to
;; `monke-ui-show-session'.
(eval-after-load 'monke
  '(when (boundp 'monke-session-display-function)
     (setq monke-session-display-function #'monke-posframe-show-session)))

(provide 'monke-posframe)
;;; monke-posframe.el ends here
