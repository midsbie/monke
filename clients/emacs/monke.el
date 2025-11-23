;;; monke.el --- Emacs client for Monke Agent Client Protocol -*- lexical-binding: t; -*-

;; Copyright (C) 2025

;; Author: Monke Team
;; Keywords: tools, ai, agent
;; Version: 0.1.0
;; Package-Requires: ((emacs "27.1") (jsonrpc "1.0.14"))

;;; Commentary:

;; Emacs client for the Monke Agent Client Protocol (ACP).
;; Provides an interface to interact with AI agents over ACP.
;;
;; Usage:
;;   M-x monke-start-server    - Start the monke daemon
;;   M-x monke-create-session  - Create a new session
;;   M-x monke-prompt          - Send a prompt to the agent
;;   M-x monke-close-session   - Close the current session
;;   M-x monke-stop-server     - Stop the daemon

;;; Code:

(require 'jsonrpc-ndjson)
(require 'monke-connection)
(require 'monke-session)
(require 'monke-ui)
(require 'cl-lib)

;;; Configuration

(defgroup monke nil
  "Emacs client for Monke Agent Client Protocol."
  :group 'tools
  :prefix "monke-")

(defcustom monke-executable "monke"
  "Path to the monke executable."
  :type 'string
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

;;; Internal state

(defvar monke--connection nil
  "Current ACP connection to the monke daemon.")

(defvar monke--active-session nil
  "Most recently used monke-session object.")

;;; Internal helpers

(defun monke--require-connection ()
  "Ensure there is an active ACP connection."
  (unless monke--connection
    (user-error "No active connection. Use `monke-start-server' first")))

(defun monke--current-project-root ()
  "Return canonical project root for the current buffer."
  (monke-session--project-root-from-directory default-directory))

(defun monke--current-file-path ()
  "Return absolute file path for the current buffer, or nil."
  (when buffer-file-name
    (expand-file-name buffer-file-name)))

(defun monke--session-for-current-context ()
  "Return the monke-session associated with the current context, or nil.

If in a session transcript buffer, return that buffer's session.
Otherwise, prefer a buffer-associated session for the current file
if any, falling back to the project-global session for the current
project. As a last resort, return `monke--active-session'."
  (or
   ;; If we're in a transcript buffer, use its session.
   (monke-ui-get-session-from-buffer (current-buffer))
   ;; Otherwise, prefer a buffer-associated session for this file.
   (let* ((file (monke--current-file-path))
          (root (and file (monke--current-project-root))))
     (when (and root file)
       (monke-session-get-buffer-session root file)))
   ;; Fall back to project-global session.
   (let ((root (monke--current-project-root)))
     (when root
       (monke-session-get-project-session root)))
   ;; Last resort: most recently used session.
   monke--active-session))

(defun monke--send-prompt (session text)
  "Render TEXT and start a turn in SESSION."
  (let ((buffer (monke-ui-get-or-create-buffer session)))
    (monke-ui-show-session session)
    (monke-ui-render-user-message buffer text)
    (monke-session-start-turn
     session
     text
     (lambda (stop-reason)
       (message "Turn completed: %s" stop-reason)))
    (setq monke--active-session session)
    (message "Prompt sent...")))

;;; Public API - Server lifecycle

;;;###autoload
(defun monke-start-server ()
  "Start the monke daemon and establish ACP connection."
  (interactive)
  (when monke--connection
    (error "Connection already active. Use `monke-stop-server' first"))

  (setq monke--connection (monke-connection-start))
  (setq monke--active-session nil)
  (message "Monke server started successfully"))

;;;###autoload
(defun monke-stop-server ()
  "Stop the monke daemon and close connection."
  (interactive)
  (unless monke--connection
    (user-error "No active connection"))
  ;; Close all known sessions.
  (maphash (lambda (_id session)
             (ignore-errors
               (monke-session-close session)))
           monke-session--registry)
  (monke-connection-stop monke--connection)
  (setq monke--connection nil)
  (message "Monke server stopped"))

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
(defun monke-create-session (&optional cwd)
  "Create a new project-global ACP session.

If CWD is non-nil, use it as the working directory and project
root; otherwise use `default-directory'. Returns the session
object."
  (interactive)
  (monke--require-connection)
  (let* ((working-dir (or cwd default-directory))
         (project-root (monke-session--project-root-from-directory working-dir))
         (session (monke-session-ensure-project-session
                   monke--connection project-root working-dir))
         (buffer (monke-ui-get-or-create-buffer session)))
    (setq monke--active-session session)
    (monke-ui-show-buffer buffer)
    (message "Session created: %s (project: %s)"
             (oref session id) project-root)
    session))

;;;###autoload
(defun monke-close-session ()
  "Close the current ACP session."
  (interactive)
  (let ((session (monke--session-for-current-context)))
    (unless session
      (user-error "No active session in current context"))
    (when (eq session monke--active-session)
      (setq monke--active-session nil))
    (monke-session-close session)
    (message "Session closed: %s" (oref session id))))

;;; Public API - Turn execution

;;;###autoload
(defun monke-prompt-project (text)
  "Send TEXT to the project-global session for the current project.
Creates a session automatically if needed."
  (interactive "sPrompt: ")
  (monke--require-connection)
  (let* ((project-root (monke--current-project-root))
         (cwd project-root)
         (session (monke-session-ensure-project-session
                   monke--connection project-root cwd)))
    (monke--send-prompt session text)))

;;;###autoload
(defun monke-prompt-buffer (text)
  "Send TEXT to the buffer-associated session for the current file.
Signals an error if the current buffer is not visiting a file."
  (interactive "sPrompt: ")
  (monke--require-connection)
  (let* ((file (monke--current-file-path)))
    (unless file
      (user-error "Current buffer is not visiting a file"))
    (let* ((project-root (monke--current-project-root))
           (cwd project-root)
           (session (monke-session-ensure-buffer-session
                     monke--connection project-root file cwd (current-buffer))))
      ;; Ensure the source buffer participates in project lifetime tracking.
      (monke-session-register-managed-buffer session (current-buffer))
      (monke--send-prompt session text))))

;;;###autoload
(defun monke-prompt (text)
  "Send TEXT to the agent and start a turn.
In a session transcript buffer, this targets that session.  In
file-visiting buffers, this targets the buffer-associated
session; otherwise it targets the project-global session."
  (interactive "sPrompt: ")
  (monke--require-connection)
  (if-let ((session (monke-ui-get-session-from-buffer (current-buffer))))
      ;; In a transcript buffer, always send follow-ups to the same session.
      (monke--send-prompt session text)
    (if (monke--current-file-path)
        (monke-prompt-buffer text)
      (monke-prompt-project text))))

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
  (cond
   ((not monke--connection)
    (message "Not connected"))
   (t
    (let* ((proto (monke-connection-protocol-version monke--connection))
           (session (monke--session-for-current-context)))
      (if (not session)
          (message "Connected (protocol v%s), no session in current context" proto)
        (message "Connected (protocol v%s), session: %s (kind: %s, project: %s, file: %s)"
                 proto
                 (oref session id)
                 (oref session kind)
                 (oref session project-root)
                 (or (oref session file-path) "-")))))))

;;;###autoload
(defun monke-show-capabilities ()
  "Display server capabilities."
  (interactive)
  (if (not monke--connection)
      (message "Not connected")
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
  (if (not monke--connection)
      (message "No connection")
    (let ((proc (jsonrpc--process monke--connection)))
      (if (process-live-p proc)
          (message "Process is running (PID: %s, status: %s)"
                   (process-id proc)
                   (process-status proc))
        (message "Process is NOT running (status: %s)"
                 (process-status proc))))))

(provide 'monke)
;;; monke.el ends here
