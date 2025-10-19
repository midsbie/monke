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
  "Currently active monke-session object.")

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
  (unless monke--connection
    (user-error "No active connection"))

  ;; Close active session first
  (when monke--active-session
    (ignore-errors (monke-close-session)))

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
  "Create a new ACP session with working directory CWD.
If CWD is nil, uses `default-directory'.
Returns the session object."
  (interactive)
  (unless monke--connection
    (user-error "No active connection. Use `monke-start-server' first"))

  (when monke--active-session
    (user-error "Session already active: %s. Close it first with `monke-close-session'"
                (oref monke--active-session id)))

  (let* ((working-dir (or cwd default-directory))
         (session (monke-session-create monke--connection working-dir))
         (buffer (monke-ui-get-or-create-buffer session)))
    (setq monke--active-session session)
    (monke-ui-show-buffer buffer)
    (message "Session created: %s" (oref session id))
    session))

;;;###autoload
(defun monke-close-session ()
  "Close the current ACP session."
  (interactive)
  (unless monke--active-session
    (user-error "No active session"))

  (monke-session-close monke--active-session)
  (message "Session closed: %s" (oref monke--active-session id))
  (setq monke--active-session nil))

;;; Public API - Turn execution

;;;###autoload
(defun monke-prompt (text)
  "Send TEXT to the agent and start a turn.
Creates a session automatically if none exists."
  (interactive "sPrompt: ")
  (unless monke--connection
    (user-error "No active connection. Use `monke-start-server' first"))

  ;; Create session if needed
  (unless monke--active-session
    (monke-create-session))

  (let ((session monke--active-session))
    ;; Render user message
    (when-let ((buffer (oref session buffer)))
      (monke-ui-render-user-message buffer text))

    ;; Start turn
    (monke-session-start-turn
     session
     text
     (lambda (stop-reason)
       (message "Turn completed: %s" stop-reason)))

    (message "Prompt sent...")))

;;;###autoload
(defun monke-cancel-turn ()
  "Cancel the currently active turn."
  (interactive)
  (unless monke--active-session
    (user-error "No active session"))

  (if-let ((turn (oref monke--active-session active-turn)))
      (progn
        (monke-turn-cancel turn)
        (message "Turn cancelled"))
    (message "No active turn")))

;;; Status and inspection

;;;###autoload
(defun monke-status ()
  "Display the current connection and session status."
  (interactive)
  (cond
   ((not monke--connection)
    (message "Not connected"))
   ((not monke--active-session)
    (message "Connected (protocol v%s) but no session created"
             (monke-connection-protocol-version monke--connection)))
   (t
    (message "Connected (protocol v%s), session: %s"
             (monke-connection-protocol-version monke--connection)
             (oref monke--active-session id)))))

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
