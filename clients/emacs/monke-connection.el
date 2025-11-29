;;; monke-connection.el --- ACP connection management -*- lexical-binding: t; -*-

;; Copyright (C) 2025

;; Author: Miguel Guedes <miguel.a.guedes@gmail.com>
;; Keywords: tools, ai, agent

;;; Commentary:

;; Connection lifecycle management for Monke ACP client.
;; Handles server process management, JSON-RPC transport, and notification routing.

;;; Code:

(require 'jsonrpc-ndjson)
(require 'json)
(require 'cl-lib)
;; Quiet byte-compiler about variables defined in monke.el.
(eval-when-compile
  (defvar monke-server-command)
  (defvar monke-prompts-dir))

;;; Internal variables

(defvar monke-connection--notification-handlers nil
  "Alist of (method . handler-fn) for incoming notifications.")

;;; Connection class

(defvar monke-connection--events-size 2000
  "Size of JSON RPC events buffer.")

(defclass monke-connection (jsonrpc-ndjson-connection)
  ((protocol-version :initform nil
                     :documentation "ACP protocol version from server")
   (capabilities :initform nil
                 :documentation "Agent capabilities from server"))
  "ACP connection to monke daemon.")

;;; Notification handling

(defun monke-connection--receive-advice (orig-fun conn msg)
  "Advice for jsonrpc-connection-receive to handle notifications and requests.
ORIG-FUN is the original function, CONN is the connection, MSG is the message."
  (let ((handled nil))
    (when (monke-connection-p conn)
      (let ((method (plist-get msg :method))
            (id (plist-get msg :id)))
        (cond
         ;; Notifications have method but no id
         ((and method (not id))
          (let ((params (plist-get msg :params))
                (handler (cdr (assoc method monke-connection--notification-handlers))))
            (when handler
              (condition-case err
                  (funcall handler conn params)
                (error
                 (message "Error handling notification %s: %s"
                          method (error-message-string err)))))))
         ;; ACP permission requests: session/request_permission
         ((and method id (string= method "session/request_permission"))
          (setq handled t)
          (require 'monke-auth)
          (let* ((params (plist-get msg :params))
                 (session-id (plist-get params :sessionId))
                 (tool-call (plist-get params :toolCall))
                 (options (plist-get params :options))
                 (meta (plist-get params :_meta))
                 (session (and session-id (monke-session--get session-id)))
                 (result (monke-auth-handle-request session tool-call options meta)))
            (jsonrpc-connection-send conn :id id :result result))))))
    (unless handled
      (funcall orig-fun conn msg))))

(defun monke-connection-register-notification-handler (method handler)
  "Register HANDLER function for METHOD notification.
HANDLER is called with (connection params) when notification arrives."
  (setf (alist-get method monke-connection--notification-handlers nil nil #'string=)
        handler))

;; Install advice for notification handling
(advice-add 'jsonrpc-connection-receive :around #'monke-connection--receive-advice)

;;; Process management

(defun monke-connection--make-process-environment ()
  "Create process environment with required variables."
  (let ((env (copy-sequence process-environment)))
    (when monke-prompts-dir
      (push (format "MONKE_PROMPTS_DIR=%s" monke-prompts-dir) env))
    env))

(defun monke-connection-start ()
  "Start the monke daemon and establish ACP connection.
Returns the connection object."
  (when (and (boundp 'monke--connection) monke--connection)
    (error "Connection already active. Use `monke-stop-server' first"))

  (message "Starting monke server...")

  (let* ((command monke-server-command)
         (process-environment (monke-connection--make-process-environment))
         (events-config `(:size ,monke-connection--events-size :format full))
         (stderr-buffer (get-buffer-create "*monke-stderr*"))
         (_ (unless (and (listp command)
                         (seq-every-p #'stringp command))
              (error "Invalid `monke-server-command'; expected list of strings")))
         (conn (make-instance
                'monke-connection
                :name "monke"
                :events-buffer-config events-config
                :process (make-process
                          :name "monke-daemon"
                          :command command
                          :coding 'utf-8
                          :connection-type 'pipe
                          :stderr stderr-buffer
                          :noquery t))))

    ;; Give the process a moment to start
    (sleep-for 0.5)

    ;; Check if process is running
    (let ((proc (jsonrpc--process conn)))
      (unless (process-live-p proc)
        (error "Process failed to start. Check *monke-stderr* buffer")))

    (message "Process started, initializing...")

    ;; Initialize connection
    (condition-case err
        (progn
          (monke-connection--initialize conn)
          (message "Monke server started (protocol version %s)"
                   (oref conn protocol-version)))
      (error
       (monke-connection-stop conn)
       (error "Failed to initialize: %s" (error-message-string err))))

    conn))

(defun monke-connection-stop (conn)
  "Stop the monke daemon and close CONN."
  (when conn
    (message "Stopping monke server...")
    (jsonrpc-shutdown conn)
    (message "Monke server stopped")))

(defun monke-connection--initialize (conn)
  "Send initialize request and verify protocol version for CONN."
  (unless conn
    (error "monke-connection--initialize: nil conn"))

  (message "Initializing connection...")
  (let* ((response (jsonrpc-request conn 'initialize nil))
         (proto    (plist-get response :protocolVersion))
         (caps     (plist-get response :agentCapabilities)))
    (unless (eq proto 1)
      (error "Unsupported protocol version: %s (expected 1)" proto))
    (oset conn protocol-version proto)
    (oset conn capabilities     caps)
    (message "Initialized: protocol v%s, capabilities: %S" proto caps)
    response))

;;; Status and inspection

(defun monke-connection-protocol-version (conn)
  "Return protocol version for CONN."
  (and conn (oref conn protocol-version)))

(defun monke-connection-capabilities (conn)
  "Return agent capabilities for CONN."
  (and conn (oref conn capabilities)))

(provide 'monke-connection)
;;; monke-connection.el ends here
