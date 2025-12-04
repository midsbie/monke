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
;;   M-x monke-session-open
;;   Open or reuse a session for the current context and focus the
;;   input area. In a session buffer or buffer-associated source
;;   buffer, move point to the input for that session. In a
;;   file-visiting buffer without an attached session, create a
;;   buffer-associated session for that file on first use.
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

;;; Keybindings

(defvar monke-command-map
  (let ((map (make-sparse-keymap)))
    (define-key map "o" #'monke-session-open)
    (define-key map "p" #'monke-session-open-project)
    (define-key map "r" #'monke-insert-region-into-input)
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

(defvar monke--active-session nil
  "Most recently used monke-session object.")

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

(defun monke--ensure-buffer-session-for-file (file &optional make-active)
  "Ensure a buffer-associated session for FILE in the current buffer.

When FILE is nil, signal a user-facing error.  Registers the
current buffer as a managed buffer for the session's project.  When
optional MAKE-ACTIVE is non-nil, also record the session as
`monke--active-session'.  Return the ensured `monke-session'
instance."
  (unless file
    (user-error "Current buffer is not visiting a file"))
  (let* ((project-root (monke--current-project-root))
         (cwd project-root)
         (session (monke-session-ensure-buffer-session
                   monke--connection project-root file cwd (current-buffer))))
    ;; Ensure the source buffer participates in project lifetime tracking.
    (monke-session-register-managed-buffer session (current-buffer))
    (when make-active
      (setq monke--active-session session))
    session))

(defun monke--open-buffer-session (file)
  "Open or create the buffer-associated session for FILE.

FILE should be the absolute path of the file to associate with the
session for the current buffer.  Signals an error when FILE is nil.
Display the session's transcript buffer and move point to the input
area, registering the current buffer as the session's source buffer."
  (let ((session (monke--ensure-buffer-session-for-file file)))
    (monke-with-visible-session-buffer session
                                       (monke-ui-goto-input))))

(defun monke--session-for-current-context ()
  "Return the monke-session attached to the current buffer, or nil.

This is a thin wrapper around `monke-session-for-buffer' and reflects
only explicit buffer→session attachments (session transcript buffers
and buffer-associated source buffers).  Project-global sessions are
reachable via their own transcript buffers, not implicitly via other
buffers."
  (monke-session-for-buffer (current-buffer)))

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
          (setq monke--active-session session)
          (message "Prompt sent..."))
      (error
       (user-error "%s" (error-message-string err))))))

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
    (monke-with-visible-session-buffer session
                                       (monke-ui-goto-input))))

;;;###autoload
(defun monke-session-open ()
  "Open or create a session for the current context and focus its input.

In a session transcript buffer or buffer-associated source buffer,
move point to the input area for that buffer's session.  In a
file-visiting buffer without an attached session, open the
buffer-associated session for the current file.  In all other
buffers, signal an error and suggest using
`monke-session-open-project' to work with a project-global session."
  (interactive)
  (monke--require-connection)
  (let* ((buffer (current-buffer))
         (session (monke-session-for-buffer buffer))
         (file (monke--current-file-path)))
    (cond
     ;; In a buffer already attached to a session (transcript or
     ;; buffer-associated source buffer), reuse that session and focus input.
     (session
      (monke-with-visible-session-buffer session
                                         (monke-ui-goto-input)))
     ;; In a file-visiting buffer without an attached session, ensure a
     ;; buffer-associated session for that file.
     (file
      (monke--open-buffer-session file))
     ;; In other buffers, require explicit use of the project-global
     ;; session entrypoint.
     (t
      (user-error "No Monke session for this buffer; use `monke-session-open-project' for a project-global session")))))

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
  (let* ((file (monke--current-file-path))
         (session (monke--ensure-buffer-session-for-file file t))
         (project-root (monke--current-project-root))
         (region-text (buffer-substring-no-properties beg end))
         (snippet (monke--build-region-snippet
                   project-root file beg end region-text)))
    (monke-with-visible-session-buffer session
                                       (monke-ui-goto-input)
                                       (insert snippet))))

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
  (monke--with-connection
   (let* ((proto (monke-connection-protocol-version monke--connection))
          (session (monke--session-for-current-context)))
     (if (not session)
         (message "Connected (protocol v%s), no session in current context" proto)
       (message "Connected (protocol v%s), session: %s (kind: %s, project: %s, file: %s)"
                proto
                (oref session id)
                (oref session kind)
                (oref session project-root)
                (or (oref session file-path) "-"))))))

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
