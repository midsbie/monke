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
;;   M-x monke-start-server
;;   Start the Monke daemon.
;;
;;   M-x monke-stop-server
;;   Stop the daemon and close all sessions.
;;
;;   M-x monke-session-open
;;   Open or reuse a session for the current context and focus the
;;   input area. In a session buffer, move point to the input. In a
;;   file-visiting buffer, use the buffer-associated session, creating
;;   it on first use. In other buffers, use the project-global session.
;;
;;   M-x monke-session-open-buffer
;;   Open the buffer-associated session for the current file and focus
;;   the input area.
;;
;;   M-x monke-session-open-project
;;   Open the project-global session for the current project and focus
;;   the input area.
;;
;;   M-x monke-close-session
;;   Close the session for the current context.
;;
;;   M-x monke-insert-region-into-input
;;   Insert the active region as editable markdown into the session
;;   input area.

;;; Code:

(require 'jsonrpc-ndjson)
(require 'monke-connection)
(require 'monke-session)
(require 'monke-ui)
(require 'monke-auth)
(require 'cl-lib)

(declare-function monke-session-for-buffer "monke-session")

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

;;; Internal state

(defvar monke--connection nil
  "Current ACP connection to the monke daemon.")

(defvar monke--active-session nil
  "Most recently used monke-session object.")

(defvar monke-session-display-function #'monke-ui-show-session
  "Function used to display a session transcript.

Called with one argument SESSION.  This can be overridden (for
example by `monke-posframe.el') to provide alternative display
backends such as posframe.")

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

(defun monke--ensure-session-visible (session)
  "Ensure SESSION's transcript is visible and return its buffer."
  (let ((buffer (monke-ui-get-or-create-buffer session)))
    ;; Only (re)display the session if we are not already inside its
    ;; transcript buffer.  Calling the display function (which may use
    ;; posframe) while already focused on a posframe-backed session can
    ;; confuse the underlying frame parenting logic and is unnecessary.
    (unless (eq (current-buffer) buffer)
      (funcall monke-session-display-function session))
    buffer))

(defun monke--session-for-current-context ()
  "Return the monke-session associated with the current context, or nil.

If in a session transcript buffer or other buffer directly associated
with a session, return that session.  Otherwise, prefer a
buffer-associated session for the current file if any, falling back to
the project-global session for the current project.  As a last resort,
return `monke--active-session'.

The mapping from buffers to sessions is implemented by
`monke-session-for-buffer' so that UI extensions (such as posframe
integration) can share the same heuristics."
  (or (monke-session-for-buffer (current-buffer))
      ;; Last resort: most recently used session.
      monke--active-session))

(defun monke--send-prompt (session text)
  "Render TEXT and start a turn in SESSION."
  (when (oref session closed)
    (user-error "Session is closed"))
  (when (oref session active-turn)
    (user-error "Turn already active in session"))
  (let ((buffer (monke--ensure-session-visible session)))
    (monke-ui-render-user-message buffer text)
    (monke-session-start-turn
     session
     text
     (lambda (stop-reason)
       (message "Turn completed: %s" stop-reason)))
    (setq monke--active-session session)
    (message "Prompt sent...")))

(defun monke--build-region-snippet (project-root file-path beg end text)
  "Build a markdown snippet for region TEXT from FILE-PATH.
PROJECT-ROOT is used to compute a relative path.  BEG and END are
the region bounds in the source buffer."
  (let* ((rel-path (if (and project-root file-path)
                       (file-relative-name file-path project-root)
                     (or file-path "")))
         (start-line (line-number-at-pos beg))
         (end-line (line-number-at-pos end))
         (line-label (if (= start-line end-line)
                         (format "line %d" start-line)
                       (format "lines %d-%d" start-line end-line)))
         (ext (file-name-extension rel-path))
         (lang (or ext "")))
    (concat
     (format "File: %s (%s)\n\n" rel-path line-label)
     (format "```%s\n" lang)
     text
     "\n```"
     "\n\n")))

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

;;;###autoload
(defun monke-clear-session ()
  "Clear the current session transcript and restart the session.

This closes the current ACP session, then immediately creates a
fresh session of the same kind and context (project vs buffer)
and shows its transcript buffer in the same window layout."
  (interactive)
  (let* ((session (monke--session-for-current-context)))
    (unless session
      (user-error "No active session in current context"))
    (let* ((project-root (oref session project-root))
           (kind (oref session kind))
           (file-path (oref session file-path))
           (cwd (oref session cwd))
           (old-buffer (oref session buffer))
           (windows (and old-buffer
                         (get-buffer-window-list old-buffer nil t))))
      ;; Close existing session by killing its transcript buffer to allow the
      ;; normal kill-buffer hooks to manage lifetime and project state.
      (when (eq session monke--active-session)
        (setq monke--active-session nil))
      (when (buffer-live-p old-buffer)
        (kill-buffer old-buffer))

      ;; Ensure we have a live connection again if it was stopped.
      (unless monke--connection
        (setq monke--connection (monke-connection-start)))
      (let* ((new-session
              (pcase kind
                ('buffer-associated
                 (monke-session-ensure-buffer-session
                  monke--connection
                  project-root
                  file-path
                  cwd
                  (or (and file-path (find-buffer-visiting file-path))
                      (current-buffer))))
                ('project-global
                 (monke-session-ensure-project-session
                  monke--connection
                  project-root
                  cwd))
                (_
                 (monke-session-ensure-project-session
                  monke--connection
                  project-root
                  cwd))))
             (new-buffer (monke-ui-get-or-create-buffer new-session)))
        (setq monke--active-session new-session)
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
(defun monke-session-open-project ()
  "Open or create the project-global session for the current project.
Display its transcript buffer and move point to the input area."
  (interactive)
  (monke--require-connection)
  (let* ((project-root (monke--current-project-root))
         (cwd project-root)
         (session (monke-session-ensure-project-session
                   monke--connection project-root cwd)))
    (setq monke--active-session session)
    (let ((buffer (monke--ensure-session-visible session)))
      (with-current-buffer buffer
        (monke-ui-goto-input)))))

;;;###autoload
(defun monke-session-open-buffer ()
  "Open or create the buffer-associated session for the current file.

Signals an error if the current buffer is not visiting a file.
Display its transcript buffer and move point to the input area."
  (interactive)
  (monke--require-connection)
  (let* ((file (monke--current-file-path)))
    (unless file
      (user-error "Current buffer is not visiting a file"))
    (let* ((project-root (monke--current-project-root))
           (cwd project-root)
           (session (monke-session-ensure-buffer-session
                     monke--connection project-root file cwd (current-buffer)))
           (buffer (monke--ensure-session-visible session)))
      ;; Ensure the source buffer participates in project lifetime tracking.
      (monke-session-register-managed-buffer session (current-buffer))
      (with-current-buffer buffer
        (monke-ui-goto-input)))))

;;;###autoload
(defun monke-session-open ()
  "Open or create a session for the current context and focus its input.

In a session transcript buffer, move point to the input area.
In a file-visiting buffer, open the buffer-associated session for
the current file.  In all other buffers, open the project-global
session for the current project."
  (interactive)
  (monke--require-connection)
  (let* ((buffer (current-buffer))
         (transcript-session (monke-ui-get-session-from-buffer buffer))
         (session (monke-session-for-buffer buffer))
         (file (monke--current-file-path)))
    (cond
     ;; In a session transcript buffer, reuse that session and focus input.
     (transcript-session
      (let ((buf (monke--ensure-session-visible transcript-session)))
        (with-current-buffer buf
          (monke-ui-goto-input))))
     ;; In a file-visiting buffer, prefer an existing buffer-associated
     ;; session; otherwise create/ensure one explicitly.
     (file
      (if (and session (eq (oref session kind) 'buffer-associated))
          (let ((buf (monke--ensure-session-visible session)))
            (with-current-buffer buf
              (monke-ui-goto-input)))
        (monke-session-open-buffer)))
     ;; In non-file buffers, reuse a project-global session when present,
     ;; otherwise create one.
     (session
      (let ((buf (monke--ensure-session-visible session)))
        (with-current-buffer buf
          (monke-ui-goto-input))))
     (t
      (monke-session-open-project)))))

;;;###autoload
(defun monke-insert-region-into-input (beg end)
  "Insert the active region into the current context's session input area.

When called from a file-visiting buffer, ensure a buffer-associated
session exists for that file, display its transcript, and insert the
region as a markdown snippet at the end of the input area so that it
can be edited before sending.  When there is no active region or the
current buffer is not visiting a file, signal an error."
  (interactive "r")
  (unless (use-region-p)
    (user-error "No active region"))
  (monke--require-connection)
  (let* ((file (monke--current-file-path)))
    (unless file
      (user-error "Current buffer is not visiting a file"))
    (let* ((project-root (monke--current-project-root))
           (cwd project-root)
           (region-text (buffer-substring-no-properties beg end))
           (session (monke-session-ensure-buffer-session
                     monke--connection project-root file cwd (current-buffer)))
           (buffer (monke--ensure-session-visible session))
           (snippet (monke--build-region-snippet
                     project-root file beg end region-text)))
      ;; Ensure the source buffer participates in project lifetime tracking.
      (monke-session-register-managed-buffer session (current-buffer))
      (setq monke--active-session session)
      (with-current-buffer buffer
        (monke-ui-goto-input)
        (insert snippet)))))

;;;###autoload
(defun monke-turn-send ()
  "Send the current input area as a new turn in the active session.

This command is intended to be used from a Monke session buffer,
where it reads the editable input area at the bottom of the
transcript, appends it as a user message, and starts a new turn."
  (interactive)
  (let* ((buffer (current-buffer))
         (session (monke-ui-get-session-from-buffer buffer)))
    (unless session
      (user-error "Not in a Monke session buffer"))
    (monke--require-connection)
    (let* ((raw-text (monke-ui-input-text))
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
