;;; monke-session.el --- Session and turn management -*- lexical-binding: t; -*-

;; Copyright (C) 2025

;; Author: Miguel Guedes <miguel.a.guedes@gmail.com>
;; Keywords: tools, ai, agent

;;; Commentary:

;; Session and turn state management for Monke ACP client.
;; Provides EIEIO classes and methods for managing sessions, turns, and
;; tool calls.
;;
;; The core session model is intentionally decoupled from any particular
;; UI or display mechanism.  Optional frontends (such as a posframe-based
;; panel) can integrate by:
;;
;;   - Using `monke-session-display-function' (defined in monke.el) to
;;     override how session transcripts are shown.
;;   - Attaching to `monke-session-before-close-hook' and
;;     `monke-session-after-close-hook' to clean up any view or buffer
;;     state when sessions are closed, without the core having to know
;;     about those integrations.

;;; Code:

(require 'monke-connection)
(require 'cl-lib)
(require 'project nil t)
;; Quiet byte-compiler about variables defined in monke.el.
(eval-when-compile
  (defvar monke-request-timeout))
;; Runtime reference to the global connection managed in monke.el.
(defvar monke--connection nil)

;;; Session lifecycle hooks

(defvar monke-session-before-close-hook nil
  "Hook run before a Monke session is closed.

Functions are called with one argument SESSION.  This is intended
for optional integrations (such as alternative UI backends) that
need to clean up view state without coupling to the core session
implementation.")

(defvar monke-session-after-close-hook nil
  "Hook run after a Monke session has been closed.

Functions are called with one argument SESSION.")

(defvar monke-session-turn-completed-hook nil
  "Hook run after a turn in a session completes successfully.

Functions are called with (SESSION TURN STOP-REASON META), where
META is the `_meta' field from the `session/prompt' response, or
nil.")

(defvar monke-session-turn-error-hook nil
  "Hook run when a turn fails or is cancelled due to an error.

Functions are called with (SESSION TURN MESSAGE ERR), where
MESSAGE is a human-readable description and ERR is the original
error object or string, when available.")

(defvar monke-session-assistant-text-hook nil
  "Hook run when assistant text is updated for an active turn.

Functions are called with (SESSION TURN FULL-TEXT META), where
FULL-TEXT is the accumulated assistant text for the turn and META
is any associated `_meta' data, or nil.")

(defvar monke-session-tool-call-hook nil
  "Hook run when a new tool call is attached to an active turn.

Functions are called with (SESSION TURN TOOL-CALL UPDATE), where
TOOL-CALL is the `monke-tool-call' instance and UPDATE is the
original ToolCallUpdate plist.")

(defvar monke-session-tool-update-hook nil
  "Hook run when a tool call is updated for an active turn.

Functions are called with (SESSION TURN TOOL-CALL UPDATE), where
TOOL-CALL is the `monke-tool-call' instance and UPDATE is the
original ToolCallUpdate plist.")

;;; ACP helpers

(defun monke-acp--concat-text-content (content-blocks)
  "Return concatenated text from ACP ToolCallContent CONTENT-BLOCKS.

CONTENT-BLOCKS is the `:content' field from a ToolCall or
ToolCallUpdate plist, typically a vector of plists as returned by
`json-parse-string'.  Returns the concatenated text, or nil when no
usable text blocks are present.

This helper is intentionally scoped to ToolCallContent.  Assistant
streaming chunks use a simpler `ContentBlock' shape
  { :type \"text\", :text STRING }
and are handled separately in `monke-session--handle-assistant-chunk'."
  (let* ((blocks (cond
                  ((vectorp content-blocks) (append content-blocks nil))
                  ((listp content-blocks) content-blocks)
                  (t nil)))
         (output ""))
    (dolist (block blocks)
      (when (and (string= (plist-get block :type) "content")
                 (plist-get block :content))
        (let* ((inner (plist-get block :content))
               (text (plist-get inner :text)))
          (when (stringp text)
            (setq output (concat output text))))))
    (and (> (length output) 0) output)))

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
   (kind :initarg :kind
         :initform nil
         :type (or null string)
         :documentation "Tool kind: read, edit, search, execute, think, delete, move")
   (locations :initarg :locations
              :initform nil
              :type (or null vector list)
              :documentation "Vector or list of tool locations (path and optional line)")
   (meta :initarg :meta
         :initform nil
         :type (or null vector list hash-table)
         :documentation "Tool metadata (display_mode, auth decisions)")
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
        :documentation "Working directory used when creating the session")
   (project-root :initarg :project-root
                 :type string
                 :documentation "Canonical project root for this session")
   (kind :initarg :kind
         :initform 'project-global
         :type symbol
         :documentation "Session kind: project-global or buffer-associated")
   (file-path :initarg :file-path
              :initform nil
              :type (or null string)
              :documentation "Absolute file path for buffer-associated sessions")
   (origin-buffer :initarg :origin-buffer
                  :initform nil
                  :type (or null buffer)
                  :documentation "Source buffer this session is attached to, for buffer-associated sessions")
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

(defvar monke-session--project-global (make-hash-table :test 'equal)
  "Hash table mapping project-root to project-global monke-session.")

(defvar monke-session--buffer-sessions (make-hash-table :test 'equal)
  "Hash table mapping (project-root . file-path) to buffer-associated monke-session.")

(defvar monke-session--project-state (make-hash-table :test 'equal)
  "Hash table mapping project-root to project state plists.

Each value has at least:
  :buffers  - list of live Monke-managed buffers for the project
  :sessions - list of monke-session objects for the project.")

(defvar-local monke-session--buffer-session nil
  "The monke-session associated with this buffer, if any.

This is set for session transcript buffers and for source buffers
participating in buffer-associated sessions.")

(defun monke-session--canonical-path (path)
  "Return canonical absolute PATH without trailing slash."
  (let* ((expanded (expand-file-name path))
         (len (length expanded)))
    (if (and (> len 1) (eq (aref expanded (1- len)) ?/))
        (substring expanded 0 (1- len))
      expanded)))

(defun monke-session--project-root-from-directory (dir)
  "Resolve canonical project root for DIR.
Uses `project-current' when available, otherwise falls back to DIR."
  (let* ((default-directory (file-name-as-directory (expand-file-name dir)))
         (proj (when (featurep 'project)
                 (project-current nil default-directory)))
         (root (cond
                ((and proj (fboundp 'project-root))
                 (project-root proj))
                ((and proj (fboundp 'project-roots))
                 (car (project-roots proj)))
                (t default-directory))))
    (monke-session--canonical-path root)))

(defun monke-session--project-key (project-root)
  "Return canonical project key for PROJECT-ROOT."
  (monke-session--canonical-path project-root))

(defun monke-session--buffer-key (project-root file-path)
  "Return key for buffer-associated session with PROJECT-ROOT and FILE-PATH."
  (cons (monke-session--project-key project-root)
        (monke-session--canonical-path file-path)))

(defun monke-session--project-state (project-root)
  "Get or create project state plist for PROJECT-ROOT."
  (let* ((key (monke-session--project-key project-root))
         (state (gethash key monke-session--project-state)))
    (unless state
      (setq state (list :buffers nil :sessions nil))
      (puthash key state monke-session--project-state))
    state))

(defun monke-session--project-update-list (project-root slot fn &optional create)
  "Update SLOT list in PROJECT-ROOT state with FN.

FN is called with the current list value (or nil) and must return
the new list value.  When CREATE is non-nil, ensure project state
exists; otherwise, when there is no existing state, return nil
without creating one."
  (let* ((state (if create
                    (monke-session--project-state project-root)
                  (let* ((key (monke-session--project-key project-root)))
                    (gethash key monke-session--project-state)))))
    (when state
      (let* ((key (monke-session--project-key project-root))
             (lst (plist-get state slot))
             (new (funcall fn lst)))
        (puthash key (plist-put state slot new) monke-session--project-state)
        new))))

(defun monke-session--project-add-session (project-root session)
  "Record SESSION as belonging to PROJECT-ROOT."
  (monke-session--project-update-list
   project-root :sessions
   (lambda (sessions)
     (if (memq session sessions)
         sessions
       (cons session sessions)))
   t))

(defun monke-session--project-remove-session (project-root session)
  "Remove SESSION from PROJECT-ROOT state, if present."
  (monke-session--project-update-list
   project-root :sessions
   (lambda (sessions)
     (delq session sessions))
   nil))

(defun monke-session--project-add-buffer (project-root buffer)
  "Record BUFFER as Monke-managed for PROJECT-ROOT."
  (monke-session--project-update-list
   project-root :buffers
   (lambda (buffers)
     (if (memq buffer buffers)
         buffers
       (cons buffer buffers)))
   t))

(defun monke-session--project-remove-buffer (project-root buffer)
  "Remove BUFFER from Monke-managed buffers for PROJECT-ROOT.
Returns the remaining list of buffers."
  (monke-session--project-update-list
   project-root :buffers
   (lambda (buffers)
     (delq buffer buffers))
   nil))

(defun monke-session--close-all-sessions-for-project (project-root)
  "Close all sessions associated with PROJECT-ROOT."
  (let* ((key (monke-session--project-key project-root))
         (state (gethash key monke-session--project-state))
         (sessions (and state (plist-get state :sessions))))
    (dolist (session (copy-sequence sessions))
      (when (and session (not (oref session closed)))
        (ignore-errors
          (monke-session-close session))))))

(defun monke-session-register-managed-buffer (session buffer)
  "Register BUFFER as a Monke-managed buffer for SESSION's project.

This arranges for project lifetime tracking and installs a
buffer-local kill-buffer hook to maintain invariants."
  (let ((project-root (oref session project-root)))
    (monke-session--project-add-buffer project-root buffer)
    (with-current-buffer buffer
      (setq-local monke-session--buffer-session session)
      (unless (memq #'monke-session--managed-buffer-kill-hook kill-buffer-hook)
        (add-hook 'kill-buffer-hook
                  #'monke-session--managed-buffer-kill-hook
                  nil t)))))

(defun monke-session--managed-buffer-kill-hook ()
  "Kill-buffer hook for Monke-managed buffers.

This hook updates project state, closes the associated session when
its transcript buffer is killed, and when the last Monke-managed
buffer for a project is removed, closes all remaining sessions for
that project."
  (when (boundp 'monke-session--buffer-session)
    (let* ((buffer (current-buffer))
           (session monke-session--buffer-session))
      (when (and (eieio-object-p session)
                 (object-of-class-p session 'monke-session)
                 (not (oref session closed)))
        (let* ((project-root (oref session project-root))
               (remaining (monke-session--project-remove-buffer project-root buffer))
               (is-transcript (eq buffer (oref session buffer))))
          ;; Killing the transcript buffer closes its session.
          (when is-transcript
            (ignore-errors
              (monke-session-close session)))
          ;; When the last Monke-managed buffer for the project is gone,
          ;; close all remaining sessions for that project.
          (when (null remaining)
            (monke-session--close-all-sessions-for-project project-root)))))))

(defun monke-session--register (session)
  "Register SESSION in the global registry."
  (let* ((id (oref session id))
         (project-root (monke-session--project-key (oref session project-root)))
         (kind (oref session kind))
         (file-path (oref session file-path)))
    (puthash id session monke-session--registry)
    (pcase kind
      ('project-global
       (when (gethash project-root monke-session--project-global)
         (error "Project-global session already exists for %s" project-root))
       (puthash project-root session monke-session--project-global))
      ('buffer-associated
       (unless file-path
         (error "Buffer-associated session requires non-nil file-path"))
       (let* ((key (monke-session--buffer-key project-root file-path)))
         (when (gethash key monke-session--buffer-sessions)
           (error "Buffer-associated session already exists for %s %s"
                  project-root file-path))
         (puthash key session monke-session--buffer-sessions))))
    (monke-session--project-add-session project-root session)))

(defun monke-session--unregister (session)
  "Unregister SESSION from the global registry."
  (let* ((id (oref session id))
         (project-root (oref session project-root))
         (kind (oref session kind))
         (file-path (oref session file-path)))
    (remhash id monke-session--registry)
    (pcase kind
      ('project-global
       (remhash (monke-session--project-key project-root)
                monke-session--project-global))
      ('buffer-associated
       (when file-path
         (remhash (monke-session--buffer-key project-root file-path)
                  monke-session--buffer-sessions))))
    (monke-session--project-remove-session project-root session)))

(defun monke-session--get (session-id)
  "Get session by SESSION-ID from registry."
  (gethash session-id monke-session--registry))

(defun monke-session-get-project-session (project-root)
  "Return project-global session for PROJECT-ROOT, or nil."
  (gethash (monke-session--project-key project-root)
           monke-session--project-global))

(defun monke-session-get-buffer-session (project-root file-path)
  "Return buffer-associated session for PROJECT-ROOT and FILE-PATH, or nil."
  (gethash (monke-session--buffer-key project-root file-path)
           monke-session--buffer-sessions))

(defun monke-session-for-buffer (buffer)
  "Return the session explicitly associated with BUFFER, or nil.

This helper reflects the buffer→session attachment maintained by
`monke-session-register-managed-buffer'.  It returns the session
for session transcript buffers and buffer-associated source buffers,
and nil for buffers that are not part of any Monke session."
  (with-current-buffer buffer
    (and (boundp 'monke-session--buffer-session)
         (eieio-object-p monke-session--buffer-session)
         (object-of-class-p monke-session--buffer-session 'monke-session)
         monke-session--buffer-session)))

(defun monke-session-ensure-project-session (conn project-root cwd)
  "Ensure there is a project-global session for PROJECT-ROOT on CONN.
Uses CWD for the server-side working directory. Returns the session."
  (let* ((root (monke-session--project-key project-root))
         (existing (monke-session-get-project-session root)))
    (or existing
        (monke-session-create conn cwd
                              :project-root root
                              :kind 'project-global
                              :file-path nil
                              :origin-buffer nil))))

(defun monke-session-ensure-buffer-session (conn project-root file-path cwd origin-buffer)
  "Ensure there is a buffer-associated session for PROJECT-ROOT and FILE-PATH on CONN.
Uses CWD for the server-side working directory. ORIGIN-BUFFER is the
buffer this session is associated with. Returns the session."
  (let* ((root (monke-session--project-key project-root))
         (file (monke-session--canonical-path file-path))
         (existing (monke-session-get-buffer-session root file)))
    (or existing
        (monke-session-create conn cwd
                              :project-root root
                              :kind 'buffer-associated
                              :file-path file
                              :origin-buffer origin-buffer))))

;;; Session lifecycle

(cl-defmethod monke-session-create ((conn monke-connection) cwd &rest slots)
  "Create a new session on CONN with working directory CWD.
Additional SLOTS are passed to the `monke-session' constructor.
Returns a monke-session object."
  (let* ((expanded-cwd (expand-file-name cwd))
         (project-root (or (plist-get slots :project-root)
                           (monke-session--project-root-from-directory expanded-cwd)))
         (slots (plist-put slots :project-root project-root))
         (request (monke-session--make-new-session-request expanded-cwd))
         (response (jsonrpc-request conn 'session/new request))
         (session-id (plist-get response :sessionId))
         (session (apply #'make-instance 'monke-session
                         :id session-id
                         :connection conn
                         :cwd expanded-cwd
                         slots)))
    (monke-session--register session)
    (message "Session created: %s (cwd: %s project: %s)"
             session-id expanded-cwd project-root)
    session))

(cl-defmethod monke-session-close ((session monke-session))
  "Close SESSION and clean up resources."
  (unless (oref session closed)
    (let ((project-root (oref session project-root))
          (transcript (oref session buffer))
          (origin (oref session origin-buffer)))
      (run-hook-with-args 'monke-session-before-close-hook session)
      ;; Cancel active turn if any
      (when-let ((turn (oref session active-turn)))
        (monke-turn-cancel turn))

      ;; Send cancel request to server
      (let* ((conn (oref session connection))
             (request (monke-session--make-cancel-request (oref session id))))
        (ignore-errors
          (jsonrpc-request conn 'session/cancel request)))

      ;; Remove buffers from project tracking and detach buffer-local state.
      (when (buffer-live-p transcript)
        (monke-session--project-remove-buffer project-root transcript)
        (with-current-buffer transcript
          (setq monke-session--buffer-session nil))
        ;; Avoid re-killing the current buffer when called from its
        ;; kill-buffer hook.
        (unless (eq transcript (current-buffer))
          (ignore-errors
            (kill-buffer transcript))))

      (when (buffer-live-p origin)
        (monke-session--project-remove-buffer project-root origin)
        (with-current-buffer origin
          (when (eq monke-session--buffer-session session)
            (setq monke-session--buffer-session nil))))

      (oset session buffer nil)
      (oset session origin-buffer nil)
      (oset session closed t)
      (monke-session--unregister session)
      (run-hook-with-args 'monke-session-after-close-hook session)
      (message "Session %s closed" (oref session id)))))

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
         (meta (plist-get response :_meta))
         (session (oref turn session)))
    (oset turn status 'completed)
    (oset turn stop-reason stop-reason)
    (oset session active-turn nil)
    (push turn (oref session turn-history))

    ;; Call completion callback if provided
    (when-let ((callback (oref turn completion-callback)))
      (funcall callback stop-reason))

    ;; Notify observers
    (run-hook-with-args 'monke-session-turn-completed-hook
                        session turn stop-reason meta)))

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

    ;; Notify observers
    (run-hook-with-args 'monke-session-turn-error-hook
                        session turn msg err)))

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
         ;; ACP assistant chunks carry a single `ContentBlock' of the form:
         ;;   { :type \"text\", :text STRING }
         ;; This is distinct from ToolCallContent slices used for tool call
         ;; start/update payloads, which are parsed by
         ;; `monke-acp--concat-text-content'.
         (text (plist-get content :text))
         (turn (oref session active-turn)))

    ;; Some providers may send many empty chunks (TEXT == \"\").
    ;; Treat those as no-ops to avoid rendering spurious empty
    ;; Assistant blocks or repeatedly re-rendering unchanged text.
    (when (and (stringp text)
               (> (length text) 0))
      (let* ((prev (oref turn accumulated-text))
             (new  (concat prev text)))
        ;; Accumulate full assistant text for this turn.
        (oset turn accumulated-text new)
        ;; Notify observers with the updated assistant text.
        (run-hook-with-args 'monke-session-assistant-text-hook
                            session turn new meta)))))

(defun monke-session--handle-tool-call (session tool-call-update)
  "Handle new tool call in SESSION with TOOL-CALL-UPDATE."
  (let* ((tool-id (plist-get tool-call-update :toolCallId))
         (title (plist-get tool-call-update :title))
         ;; Extract preview from :content, not :title
         (preview (monke-acp--concat-text-content
                   (plist-get tool-call-update :content)))
         ;; Extract new structured fields
         (kind (plist-get tool-call-update :kind))
         (locations (plist-get tool-call-update :locations))
         (meta (plist-get tool-call-update :_meta))
         (turn (oref session active-turn))
         (tool-call (make-instance 'monke-tool-call
                                   :id tool-id
                                   :name title
                                   :preview (or preview title "")
                                   :kind kind
                                   :locations locations
                                   :meta meta)))

    ;; Store tool call in turn
    (puthash tool-id tool-call (oref turn tool-calls))

    ;; Notify observers
    (run-hook-with-args 'monke-session-tool-call-hook
                        session turn tool-call tool-call-update)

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
      (when-let* ((content-blocks (plist-get tool-update :content))
                  (output (monke-acp--concat-text-content content-blocks)))
        (oset tool-call output output))

      ;; Update kind if provided
      (when-let ((kind (plist-get tool-update :kind)))
        (oset tool-call kind kind))

      ;; Update locations if provided
      (when-let ((locations (plist-get tool-update :locations)))
        (oset tool-call locations locations))

      ;; Update meta if provided
      (when-let ((meta (plist-get tool-update :_meta)))
        (oset tool-call meta meta))

      (oset tool-call end-time (current-time))

      ;; Notify observers
      (run-hook-with-args 'monke-session-tool-update-hook
                          session turn tool-call tool-update))))

;;; Request builders

(defun monke-session--format-meta-error (meta)
  "Format error information from META into a human-readable string.

META is the `_meta` field from a `session/prompt` response.  Returns
nil when META does not look like an error DTO."
  (let* ((code (plist-get meta :code))
         (summary (plist-get meta :summary))
         (source (plist-get meta :source))
         (context (plist-get meta :context))
         (cause (when (and (listp context)
                           (plist-member context :cause))
                  (plist-get context :cause))))
    (when (or code summary cause)
      (let* ((label
              (cond
               ((and source code) (format "[%s] %s" source code))
               (source (format "[%s]" source))
               (code code)
               (t "[error]")))
             (base (if summary
                       (format "%s: %s" label summary)
                     label)))
        (if (and (stringp cause) (> (length cause) 0))
            (format "%s\n\nDetails: %s" base cause)
          base)))))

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
