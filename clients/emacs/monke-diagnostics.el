;;; monke-diagnostics.el --- Diagnostics collection helpers -*- lexical-binding: t; -*-

;;; Commentary:
;;
;; Helpers for collecting and summarising diagnostics for the current buffer.
;;
;; This module provides a small, focused API:
;;
;;   - `monke-diagnostics-for-buffer' returns a normalised list of
;;     diagnostics for a buffer, preferring Flymake when available and
;;     falling back to Flycheck.
;;
;;   - `monke-diagnostics-report-string' turns such a list into a
;;     concise, human-readable report string suitable for display in a
;;     Monke session transcript or inclusion in prompts.
;;
;; The functions here deliberately avoid any LLM- or prompt-specific
;; behaviour.  They are concerned only with collecting diagnostics and
;; presenting them as plain text.

;;; Code:

(require 'cl-lib)

;; Diagnostics model

(defun monke-diagnostics--make (line col severity message checker)
  "Construct a normalised diagnostic plist.

LINE and COL are 1-based integers describing the position of the
diagnostic.  SEVERITY and CHECKER are strings, and MESSAGE is the
human-readable diagnostic text."
  (list :line line
        :col col
        :severity severity
        :message message
        :checker checker))

;; Flymake integration

(defun monke-diagnostics--collect-flymake (buffer)
  "Collect Flymake diagnostics for BUFFER, if any.

Returns a list of normalised diagnostic plists or nil when Flymake
is not active or there are no diagnostics."
  (when (and (bound-and-true-p flymake-mode)
             (require 'flymake nil t))
    (with-current-buffer buffer
      (let* ((diags (flymake-diagnostics))
             (result nil))
        (dolist (diag diags (nreverse result))
          (let* ((beg (flymake-diagnostic-beg diag))
                 (buf (flymake-diagnostic-buffer diag))
                 (type (flymake-diagnostic-type diag))
                 (backend (flymake-diagnostic-backend diag))
                 (text (flymake-diagnostic-text diag)))
            (when (and buf beg)
              (with-current-buffer buf
                (save-excursion
                  (goto-char beg)
                  (let* ((line (line-number-at-pos beg))
                         ;; Emacs columns are 0-based; convert to 1-based
                         (col (1+ (current-column)))
                         (severity (if type
                                       (symbol-name type)
                                     "unknown"))
                         (checker (cond
                                   ((stringp backend) backend)
                                   ((symbolp backend) (symbol-name backend))
                                   ((functionp backend) (format "%s" backend))
                                   (t "flymake"))))
                    (push (monke-diagnostics--make
                           line col severity text checker)
                          result)))))))))))

;; Flycheck integration

(defun monke-diagnostics--collect-flycheck (_buffer)
  "Collect Flycheck diagnostics for current buffer, if any.

Returns a list of normalised diagnostic plists or nil when Flycheck
is not active or there are no diagnostics."
  (when (and (bound-and-true-p flycheck-mode)
             (require 'flycheck nil t))
    (let ((errors flycheck-current-errors)
          (result nil))
      (dolist (err errors (nreverse result))
        (let* ((line (or (flycheck-error-line err) 1))
               ;; Flycheck columns are already 1-based when non-nil.
               (col (or (flycheck-error-column err) 1))
               (level (flycheck-error-level err))
               (checker (flycheck-error-checker err))
               (severity (if level
                             (symbol-name level)
                           "unknown"))
               (checker-name (cond
                              ((and checker (fboundp 'flycheck-checker-name))
                               (symbol-name (flycheck-checker-name checker)))
                              (checker
                               (symbol-name checker))
                              (t "flycheck")))
               (message (or (flycheck-error-message err) "")))
          (push (monke-diagnostics--make
                 line col severity message checker-name)
                result))))))

;;; Public API

(defun monke-diagnostics-for-buffer (&optional buffer)
  "Return normalised diagnostics for BUFFER, preferring Flymake.

When BUFFER is nil, use the current buffer.  The return value is a
list of plists of the form:

  (:line LINE :col COL :severity SEVERITY :message MESSAGE :checker CHECKER)

When no diagnostics are available, return nil."
  (let* ((buf (or buffer (current-buffer)))
         (flymake-diags (monke-diagnostics--collect-flymake buf)))
    (or flymake-diags
        (with-current-buffer buf
          (monke-diagnostics--collect-flycheck buf)))))

(defconst monke-diagnostics--max-report-count 50
  "Maximum number of diagnostics included in a formatted report.")

(defun monke-diagnostics-report-string (buffer diagnostics)
  "Format DIAGNOSTICS for BUFFER into a human-readable report string.

DIAGNOSTICS is a list in the shape returned by
`monke-diagnostics-for-buffer'.  BUFFER is used only to derive a
file label for the report header.

The returned string is suitable for inclusion in a Monke session
transcript or as part of a prompt.  When DIAGNOSTICS is nil or
empty, returns a short string indicating that no diagnostics were
found."
  (let* ((diags (cl-copy-list diagnostics))
         (file-label (with-current-buffer buffer
                       (or buffer-file-name
                           (buffer-name)
                           "unknown buffer"))))
    (cond
     ((or (null diags)
          (null (car-safe diags)))
      (format "Diagnostics for %s:\n\n- No diagnostics found.\n" file-label))
     (t
      ;; Sort diagnostics by line / column for a stable report.
      (setq diags
            (cl-sort diags #'<
                     :key (lambda (d)
                            (+ (* 100000 (plist-get d :line))
                               (plist-get d :col)))))
      (let* ((total (length diags))
             (limit (min total monke-diagnostics--max-report-count))
             (shown (cl-subseq diags 0 limit))
             (lines
              (mapcar
               (lambda (d)
                 (let ((line (plist-get d :line))
                       (col (plist-get d :col))
                       (severity (plist-get d :severity))
                       (checker (plist-get d :checker))
                       (message (plist-get d :message)))
                   (format "- line %d, col %d (%s, %s): %s"
                           line col severity checker message)))
               shown))
             (header (format "Diagnostics for %s:\n\n" file-label))
             (body (mapconcat #'identity lines "\n"))
             (tail (if (< limit total)
                       (format "\n\n... (%d more diagnostics omitted)\n"
                               (- total limit))
                     "\n")))
        (concat header body tail))))))

(provide 'monke-diagnostics)

;;; monke-diagnostics.el ends here

