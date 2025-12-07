;;; monke-dev.el --- Development helpers for Monke Emacs client -*- lexical-binding: t; -*-

;;; Commentary:
;;
;; Helpers for iterating on the Monke Emacs client without restarting
;; Emacs.  The main entrypoint is `monke-dev-reload', which unloads all
;; Monke-related features, reloads them from the current checkout, and
;; restarts the daemon with development-friendly defaults.

;;; Code:

(require 'cl-lib)
(require 'project nil t)

(defvar monke-dev--env-loaded nil
  "Non-nil if the .env file has been loaded into the environment.")

(defun monke-dev--root ()
  "Return the Monke repository root directory.

When `monke-dev.el' is loaded from disk, this is derived from its
location (assuming it lives under clients/emacs/).  As a
fallback, when `project.el' is available, use the current
project's root if it exists."
  (or
   ;; Preferred: derive root relative to this file on disk.
   (when load-file-name
     (let* ((emacs-dir (file-name-directory load-file-name))
            (root (expand-file-name "../.." emacs-dir)))
       (when (file-directory-p root)
         root)))
   ;; Fallback: use project root when available.
   (when (featurep 'project)
     (when-let ((proj (project-current nil default-directory)))
       (let ((root (if (fboundp 'project-root)
                       (project-root proj)
                     (car (project-roots proj)))))
         (when (and root (file-directory-p root))
           root))))
   (error "monke-dev--root: could not determine repo root; load monke-dev.el from disk or run inside a Monke project")))

(defun monke-dev-reload ()
  "Reload the Monke Emacs client and restart the daemon.

This is intended for development.  It:

  - Stops any running Monke daemon.
  - Unloads Monke-related features.
  - Reloads all Monke Emacs modules from the current checkout.
  - Sets development-friendly defaults (server command, event buffer size,
    posframe enabled).
  - Starts a fresh daemon."
  (interactive)
  (let* ((root (monke-dev--root))
         (emacs-dir (expand-file-name "clients/emacs" root))
         (features '(jsonrpc-ndjson monke-connection monke-auth monke-session
                                    monke-ui monke-posframe monke-diagnostics
                                    monke)))
    (unless monke-dev--env-loaded
      (let ((env-file (expand-file-name ".env" root)))
        (when (file-exists-p env-file)
          (with-temp-buffer
            (message "Loading .env from %s" (expand-file-name ".env" root))
            (insert-file-contents-literally
             (expand-file-name ".env" root))
            (while (not (eobp))
              (let ((line (string-trim (buffer-substring-no-properties
                                        (line-beginning-position)
                                        (line-end-position)))))
                (when (string-match "^\\([^=]+\\)=\\(.*\\)$" line)
                  (message "Setting env var %s" (match-string 1 line))
                  (setenv (match-string 1 line) (match-string 2 line))))
              (forward-line 1))
            (setq monke-dev--env-loaded t)))))
    ;; Stop server if available.
    (when (fboundp 'monke-stop-server)
      (ignore-errors (monke-stop-server)))
    ;; Unload features so we get a clean slate.
    (let ((prefix (and (boundp 'monke-keymap-prefix) monke-keymap-prefix)))
      (dolist (f features)
        (and (featurep f) (ignore-errors (unload-feature f t))))
      (and prefix (ignore-errors (keymap-unset global-map prefix t))))
    ;; Ensure clients/emacs is on load-path for subsequent requires.
    (add-to-list 'load-path emacs-dir)
    ;; Reload modules from the checkout.
    (dolist (f features)
      (let ((file (expand-file-name (format "%s.el" f) emacs-dir)))
        (and (file-exists-p file) (load file nil t))))
    ;; Alternatively:
    ;; (customize-set-variable 'monke-keymap-prefix (kbd "C-x m"))
    (monke--set-keymap-prefix 'monke-keymap-prefix (kbd "C-x m"))
    ;; Development defaults.
    (setq monke-server-command '("go" "run" "./cmd/monke" "--log=/tmp/monke.log" "daemon")
          monke-connection--events-size 100000
          monke-posframe-enabled t)
    ;; Start fresh server.
    (let ((default-directory root))
      (monke-start-server))
    (message "Monke dev reload complete (root: %s)" root)))

(provide 'monke-dev)
;;; monke-dev.el ends here
