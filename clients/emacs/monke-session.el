;;; monke-session.el --- Session and turn management -*- lexical-binding: t; -*-

;; Copyright (C) 2025

;; Author: Monke Team
;; Keywords: tools, ai, agent

;;; Commentary:

;; Session and turn state management for Monke ACP client.
;; Provides EIEIO classes and methods for managing sessions, turns, and tool calls.

;;; Code:

(require 'monke-connection)
(require 'cl-lib)

;;; EIEIO Classes

(defclass monke-tool-call ()
  ((id :initarg :id
       :type string
       :documentation "Tool call ID from ACP")
   (name :initarg :name
         :initform ""
         :type string
         :documentation "Tool name")
   (preview :initarg :preview
            :initform ""
            :type string
            :documentation "Human-readable preview")
   (status :initform 'started
           :type symbol
           :documentation "Status: started, completed, failed")
   (output :initform ""
           :type string
           :documentation "Tool output text")
   (title :initform nil
          :type (or null string)
          :documentation "Optional title from update")
   (start-time :initarg :start-time
               :initform (current-time)
               :type list
               :documentation "Start time")
   (end-time :initform nil
             :type (or null list)
             :documentation "End time")
   (buffer-marker :initform nil
                  :type (or null marker)
                  :documentation "Buffer position marker"))
  "Represents a single tool call within a turn.")

(defclass monke-turn ()
  ((session :initarg :session
            :type monke-session
            :documentation "Parent session")
   (user-text :initarg :user-text
              :type string
              :documentation "User's prompt text")
   (start-time :initarg :start-time
               :initform (current-time)
               :type list
               :documentation "Turn start time")
   (status :initform 'active
           :type symbol
           :documentation "Status: active, completed, cancelled")
   (accumulated-text :initform ""
                     :type string
                     :documentation "Accumulated assistant text")
   (tool-calls :initform (make-hash-table :test 'equal)
               :type hash-table
               :documentation "Tool calls by ID")
   (stop-reason :initform nil
                :type (or null symbol)
                :documentation "Stop reason when completed")
   (completion-callback :initarg :completion-callback
                        :initform nil
                        :type (or null function)
                        :documentation "Called when turn completes"))
  "Represents a single turn (user prompt + agent response).")

(defclass monke-session ()
  ((id :initarg :id
       :type string
       :documentation "Session ID from server")
   (connection :initarg :connection
               :type monke-connection
               :documentation "Parent connection")
   (cwd :initarg :cwd
        :type string
        :documentation "Working directory")
   (buffer :initform nil
           :type (or null buffer)
           :documentation "Associated display buffer")
   (active-turn :initform nil
                :type (or null monke-turn)
                :documentation "Currently active turn")
   (turn-history :initform nil
                 :type list
                 :documentation "List of completed turns")
   (closed :initform nil
           :type boolean
           :documentation "Whether session is closed"))
  "Represents an ACP session with state tracking.")

;;; Session registry

(defvar monke-session--registry (make-hash-table :test 'equal)
  "Hash table mapping session-id to monke-session objects.")

(defun monke-session--register (session)
  "Register SESSION in the global registry."
  (puthash (oref session id) session monke-session--registry))

(defun monke-session--unregister (session)
  "Unregister SESSION from the global registry."
  (remhash (oref session id) monke-session--registry))

(defun monke-session--get (session-id)
  "Get session by SESSION-ID from registry."
  (gethash session-id monke-session--registry))

;;; Session lifecycle

(cl-defmethod monke-session-create ((conn monke-connection) cwd)
  "Create a new session on CONN with working directory CWD.
Returns a monke-session object."
  (let* ((expanded-cwd (expand-file-name cwd))
         (request (monke-session--make-new-session-request expanded-cwd))
         (response (jsonrpc-request conn 'session/new request))
         (session-id (plist-get response :sessionId))
         (session (make-instance 'monke-session
                                 :id session-id
                                 :connection conn
                                 :cwd expanded-cwd)))
    (monke-session--register session)
    (message "Session created: %s (cwd: %s)" session-id expanded-cwd)
    session))

(cl-defmethod monke-session-close ((session monke-session))
  "Close SESSION and clean up resources."
  (when (oref session closed)
    (error "Session already closed"))

  ;; Cancel active turn if any
  (when-let ((turn (oref session active-turn)))
    (monke-turn-cancel turn))

  ;; Send cancel request to server
  (let* ((conn (oref session connection))
         (request (monke-session--make-cancel-request (oref session id))))
    (jsonrpc-request conn 'session/cancel request))

  (oset session closed t)
  (monke-session--unregister session)
  (message "Session %s closed" (oref session id)))

;;; Turn lifecycle

(cl-defmethod monke-session-start-turn ((session monke-session) text &optional callback)
  "Start a new turn in SESSION with user TEXT.
Optional CALLBACK is called when turn completes with (stop-reason).
Returns the monke-turn object."
  (when (oref session closed)
    (error "Session is closed"))

  (when (oref session active-turn)
    (error "Turn already active in session"))

  (let ((turn (make-instance 'monke-turn
                             :session session
                             :user-text text
                             :start-time (current-time)
                             :completion-callback callback)))
    (oset session active-turn turn)

    ;; Send prompt request asynchronously. We use a generous timeout because
    ;; turns can legitimately take a while, and we need to clean up session
    ;; state when jsonrpc times out so that subsequent turns are not blocked.
    (let* ((conn (oref session connection))
           (request (monke-session--make-prompt-request (oref session id) text))
           (timeout monke-request-timeout))
      (apply #'jsonrpc-async-request
             conn
             'session/prompt
             request
             :success-fn (lambda (response)
                           (monke-turn--handle-completion turn response))
             :error-fn (lambda (err)
                         (monke-turn--handle-error turn err))
             (append
              (when timeout
                (list :timeout timeout
                      :timeout-fn (lambda ()
                                    (monke-turn--handle-error
                                     turn
                                     "Turn timed out waiting for agent response"))))
              nil)))

    turn))

(cl-defmethod monke-turn-cancel ((turn monke-turn))
  "Cancel TURN execution."
  (when (eq (oref turn status) 'active)
    (let* ((session (oref turn session))
           (conn (oref session connection))
           (request (monke-session--make-cancel-request (oref session id))))
      ;; Send cancellation notification
      (jsonrpc-notify conn 'session/cancel request)
      (oset turn status 'cancelled)
      (oset session active-turn nil))))

(defun monke-turn--handle-completion (turn response)
  "Handle successful completion of TURN with RESPONSE."
  (let* ((stop-reason-raw (plist-get response :stopReason))
         (stop-reason (if (stringp stop-reason-raw)
                          (intern stop-reason-raw)
                        stop-reason-raw))
         (session (oref turn session)))
    (oset turn status 'completed)
    (oset turn stop-reason stop-reason)
    (oset session active-turn nil)
    (push turn (oref session turn-history))

    ;; Call completion callback if provided
    (when-let ((callback (oref turn completion-callback)))
      (funcall callback stop-reason))

    ;; Notify UI
    (require 'monke-ui)
    (when-let ((buffer (oref session buffer)))
      (monke-ui-render-turn-end buffer stop-reason))))

(defun monke-turn--handle-error (turn err)
  "Handle error during TURN execution with ERR."
  (let* ((session (oref turn session))
         (msg (cond
               ((null err) "Unknown error")
               ((stringp err) err)
               (t (error-message-string err)))))
    (oset turn status 'cancelled)
    (oset session active-turn nil)
    (message "Turn error: %s" msg)

    ;; Notify UI
    (require 'monke-ui)
    (when-let ((buffer (oref session buffer)))
      (monke-ui-render-error buffer (format "Turn failed: %s" msg)))))

;;; Session update handling

(defun monke-session-handle-update (conn params)
  "Handle session/update notification on CONN with PARAMS.
Routes update to appropriate session and handler."
  (let* ((session-id (plist-get params :sessionId))
         (update (plist-get params :update))
         ;; ACP uses \"_meta\" for extension data.
         (meta (plist-get params :_meta))
         (session (monke-session--get session-id)))

    (cond
     ((not session)
      (message "Warning: Received update for unknown session: %s" session-id))
     ((not (oref session active-turn))
      (message "Warning: Received update for session without active turn: %s" session-id))
     (t
      ;; Route to specific handler based on update discriminant.
      (pcase (plist-get update :sessionUpdate)
        ("agent_message_chunk"
         (monke-session--handle-assistant-chunk session update meta))
        ("tool_call"
         (monke-session--handle-tool-call session update))
        ("tool_call_update"
         (monke-session--handle-tool-update session update))
        (_ nil))))))

(defun monke-session--handle-assistant-chunk (session chunk meta)
  "Handle assistant message chunk in SESSION with CHUNK and META."
  (let* ((content (plist-get chunk :content))
         ;; ACP text content block: { \"type\": \"text\", \"text\": STRING }
         (text (plist-get content :text))
         (turn (oref session active-turn)))

    (when (stringp text)
      (let* ((prev (oref turn accumulated-text))
             (new  (concat prev text)))
        ;; Accumulate full assistant text for this turn.
        (oset turn accumulated-text new)
        ;; Re-render the entire assistant message so markdown and other
        ;; context-sensitive formatting see the full text.
        (require 'monke-ui)
        (when-let ((buffer (oref session buffer)))
          (monke-ui-render-assistant-message buffer new))))))

(defun monke-session--handle-tool-call (session tool-call-update)
  "Handle new tool call in SESSION with TOOL-CALL-UPDATE."
  (let* ((tool-id (plist-get tool-call-update :toolCallId))
         (title (plist-get tool-call-update :title))
         (turn (oref session active-turn))
         (tool-call (make-instance 'monke-tool-call
                                   :id tool-id
                                   :name title
                                   :preview title
                                   )))

    ;; Store tool call in turn
    (puthash tool-id tool-call (oref turn tool-calls))

    ;; Render to buffer
    (require 'monke-ui)
    (when-let ((buffer (oref session buffer)))
      (monke-ui-render-tool-call buffer tool-call))

    ;; Tool calls mark the end of the current assistant message segment.
    ;; Reset accumulated assistant text so that subsequent chunks form a
    ;; new message after the tool.
    (oset turn accumulated-text "")))

(defun monke-session--handle-tool-update (session tool-update)
  "Handle tool call update in SESSION with TOOL-UPDATE."
  (let* ((tool-id (plist-get tool-update :toolCallId))
         (turn (oref session active-turn))
         (tool-call (gethash tool-id (oref turn tool-calls))))

    (if (not tool-call)
        (message "Warning: Received update for unknown tool call: %s" tool-id)
      ;; Update status (ACP encodes this as a string).
      (when-let ((status (plist-get tool-update :status)))
        (oset tool-call status
              (pcase status
                ("completed" 'completed)
                ("failed" 'failed)
                (_ 'started))))

      ;; Update title if provided
      (when-let ((title (plist-get tool-update :title)))
        (oset tool-call title title))

      ;; Extract textual output from ToolCallContent blocks.
      (when-let ((content-blocks (plist-get tool-update :content)))
        (let ((output "")
              ;; `json-parse-buffer` uses vectors for JSON arrays.
              (blocks (if (vectorp content-blocks)
                          (append content-blocks nil)
                        content-blocks)))
          (dolist (block blocks)
            ;; We only care about \"content\" variants containing a text block.
            (when (and (string= (plist-get block :type) "content")
                       (plist-get block :content))
              (let* ((inner (plist-get block :content))
                     (text (plist-get inner :text)))
                (when (stringp text)
                  (setq output (concat output text))))))
          (oset tool-call output output)))

      (oset tool-call end-time (current-time))

      ;; Update buffer
      (require 'monke-ui)
      (when-let ((buffer (oref session buffer)))
        (monke-ui-update-tool-call buffer tool-call)))))

;;; Request builders

(defun monke-session--make-new-session-request (cwd)
  "Create session/new request with CWD."
  `(:cwd ,cwd :mcpServers []))

(defun monke-session--make-prompt-request (session-id text)
  "Create session/prompt request for SESSION-ID with TEXT."
  `(:sessionId ,session-id
               :prompt [(:type "text" :text ,text)]))

(defun monke-session--make-cancel-request (session-id)
  "Create session/cancel request for SESSION-ID."
  `(:sessionId ,session-id))

;;; Initialization

(defun monke-session--init-notification-handlers ()
  "Register session-related notification handlers."
  (monke-connection-register-notification-handler
   "session/update"
   #'monke-session-handle-update))

;; Register handlers on load
(monke-session--init-notification-handlers)

(provide 'monke-session)
;;; monke-session.el ends here
