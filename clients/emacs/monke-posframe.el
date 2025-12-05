;;; monke-posframe.el --- Posframe helpers for Monke prompts -*- lexical-binding: t; -*-

;; Optional posframe-based UI helpers for the Monke Emacs client.
;;
;; This module is intentionally decoupled from the core session/view
;; model.  It provides small, reusable primitives for creating and
;; hiding posframe-based prompts anchored to the current window,
;; without taking over session display or lifetime management.
;;
;; Higher-level integrations (such as project-level prompt commands or
;; posframe-backed authorization prompts) can build on these helpers by
;; providing their own commands that render content into a posframe
;; buffer and collect user input.

;;; Code:

(require 'cl-lib)

;; Posframe is an optional dependency.
(declare-function posframe-show "posframe")
;; Poshandler symbol used for positioning; declared here to keep the
;; byte-compiler quiet without requiring posframe eagerly.
(declare-function posframe-poshandler-window-bottom-center "posframe")

;;; Customization

(defcustom monke-posframe-enabled nil
  "Whether to enable Monke posframe-based prompts.

When non-nil and when the `posframe' library is available, Monke
extensions may use posframe to display in-buffer prompts anchored
to the current window."
  :type 'boolean
  :group 'monke)

(defcustom monke-posframe-height-ratio 0.35
  "Fraction of the source window height used for posframe prompts.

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

;;; Minor mode for buffers that want posframe prompts

(defvar monke-posframe-source-mode-map
  (let ((map (make-sparse-keymap)))
    (define-key map (kbd "C-c C-p") #'monke-posframe-prompt)
    map)
  "Keymap for `monke-posframe-source-mode'.

This minor mode can be enabled in Monke-related buffers so that a
posframe prompt command is available without the core modes
depending directly on posframe.")

(define-minor-mode monke-posframe-source-mode
  "Minor mode enabling posframe prompt keys in Monke buffers."
  :lighter ""
  :keymap monke-posframe-source-mode-map)

;; When the minibuffer is activated (e.g. via `M-x` or other commands
;; that prompt the user), hide all active posframes so they do not
;; obscure the echo area or minibuffer.
(add-hook 'minibuffer-setup-hook #'monke-posframe-hide-all)

;;; Internal state

(defvar monke-posframe--frames nil
  "List of active Monke posframe frame references, if any.")

;;; Helpers

(defun monke-posframe--available-p ()
  "Return non-nil if posframe is available and enabled."
  (and monke-posframe-enabled
       (require 'posframe nil t)))

(defun monke-posframe--anchor-window ()
  "Return the window to anchor a Monke posframe to.

Currently this is simply the selected window."
  (selected-window))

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

When optional CLEANUP is non-nil, also clear any persistent
visibility state associated with the frames.  Currently CLEANUP is
ignored but kept for future compatibility."
  (ignore cleanup)
  (let ((frames monke-posframe--frames))
    (setq monke-posframe--frames nil)
    (dolist (frame frames)
      (when (frame-live-p frame)
        (ignore-errors
          (delete-frame frame))))))

;;; High-level entrypoints

;;;###autoload
(defun monke-posframe-prompt ()
  "Placeholder command for future posframe-based prompts.

This command is intended to be bound in `monke-posframe-source-mode'
and will eventually show a posframe in the current buffer to collect
user input without leaving the source window."
  (interactive)
  (user-error "Posframe prompts are not implemented yet"))

(provide 'monke-posframe)
;;; monke-posframe.el ends here

