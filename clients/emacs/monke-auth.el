;;; monke-auth.el --- Tool authorization prompts -*- lexical-binding: t; -*-

;;; Commentary:
;;
;; Tool authorization handling for the Emacs client.
;;
;; The ACP server sends `session/request_permission' requests whenever
;; the agent needs user approval before running a tool.  This module
;; is responsible for:
;;
;;   - Rendering a short, inline banner in the session transcript
;;     describing what the tool wants to do.
;;   - Prompting the user in the minibuffer to choose among the
;;     server-provided permission options.
;;   - Returning the chosen option's opaque `:optionId' back to the
;;     server in a `selected' outcome, or a `cancelled' outcome when
;;     the user aborts.
;;
;; The client MUST NOT hard-code option identifiers.  Instead, it
;; derives behaviour from each option's `:kind' and `:name', and
;; echoes back the provided `:optionId' unchanged.

;;; Code:

(require 'cl-lib)
(require 'monke-session)
(require 'monke-ui)

(declare-function monke-acp--concat-text-content "monke-session")

;;; Customization

(defcustom monke-auth-prompt-function #'monke-auth--prompt-minibuffer
  "Function used to prompt for tool authorization.

The function is called with four arguments:

  (SESSION TOOL-CALL OPTIONS META)

SESSION is the `monke-session' instance associated with the request
or nil when the session is unknown.  TOOL-CALL is the ACP
ToolCallUpdate plist as decoded by `json-parse-string'.  OPTIONS is
a list of normalized permission option plists of the form:

  (:kind STRING :name STRING :optionId STRING)

META is the `_meta' field from the request, or nil.

The function should return either one of the OPTION plists to select
that option, or nil to signal that the request was cancelled."
  :type 'function
  :group 'monke)

;;; Internal helpers

(defun monke-auth--normalize-options (options)
  "Normalize permission OPTIONS into a list of plists.

OPTIONS is the raw `:options' field from the ACP request, typically
a vector of plists as returned by `json-parse-string'.  The return
value is a list of simplified plists, each containing at least
`:kind', `:name', and `:optionId' when present and well-formed."
  (let* ((seq (cond
               ((vectorp options) (append options nil))
               ((listp options) options)
               (t nil)))
         (normalized nil))
    (dolist (opt seq (nreverse normalized))
      (let ((kind (plist-get opt :kind))
            (name (plist-get opt :name))
            (option-id (plist-get opt :optionId)))
        (when (and (stringp kind)
                   (stringp name)
                   (stringp option-id))
          (push (list :kind kind
                      :name name
                      :optionId option-id)
                normalized))))))

(defconst monke-auth--permission-kinds
  '((allow-once "allow_once" "allow once for this call")
    (allow-always "allow_always" "allow and remember for future calls")
    (reject-once "reject_once" "deny this call")
    (reject-always "reject_always" "deny and remember for future calls"))
  "Permission kinds supported by Monke authorization.

Each entry is of the form (SYMBOL STRING DESCRIPTION).  SYMBOL is
an internal identifier, STRING is the wire-level `:kind' value,
and DESCRIPTION is a short user-facing explanation.")

(defun monke-auth--kind-symbol (kind)
  "Return an internal symbol for permission KIND string.

KIND is the wire-level `:kind' string from the server."
  (cl-some (lambda (entry)
             (when (string= kind (nth 1 entry))
               (car entry)))
           monke-auth--permission-kinds))

(defun monke-auth--kind-description (kind-symbol)
  "Return a human-readable description for KIND-SYMBOL."
  (or (nth 2 (assq kind-symbol monke-auth--permission-kinds))
      "permission option"))

(defun monke-auth--tool-label (tool-call)
  "Return a short label describing TOOL-CALL."
  (or (plist-get tool-call :title)
      (let ((id (plist-get tool-call :toolCallId)))
        (if (stringp id)
            (format "Tool %s" id)
          "Tool call"))))

(defun monke-auth--extract-permission-text (tool-call)
  "Extract human-readable permission text from TOOL-CALL, if any.

The server encodes this as a `ToolCallContent' slice containing
text content blocks.  We mirror the extraction logic used in the
Go implementation, concatenating all text segments."
  (monke-acp--concat-text-content (plist-get tool-call :content)))

(defun monke-auth--make-choice-pairs (options)
  "Build `completing-read' choices from OPTIONS.

Returns an alist of (DISPLAY . OPTION) pairs, where DISPLAY is a
user-facing label and OPTION is one of the normalized option
plists."
  (cl-loop
   for opt in options
   for kind = (monke-auth--kind-symbol (plist-get opt :kind))
   for name = (plist-get opt :name)
   for base-label = (if (and (stringp name) (> (length name) 0))
                        name
                      (symbol-name kind))
   for desc = (monke-auth--kind-description kind)
   for display = (if desc
                     (format "%s (%s)" base-label desc)
                   base-label)
   when kind
   collect (cons display opt)))

(defun monke-auth--ensure-session-buffer (session)
  "Return SESSION's transcript buffer, creating it if needed.

This helper centralizes buffer resolution for authorization banners
without making any display decisions."
  (when session
    (monke-ui-get-or-create-buffer session)))

(defun monke-auth--render-request-banner (session tool-call options)
  "Render an inline authorization banner for SESSION.

TOOL-CALL is the ToolCallUpdate plist.  OPTIONS is the list of
normalized permission options."
  (when session
    (let* ((label (monke-auth--tool-label tool-call))
           (text (or (monke-auth--extract-permission-text tool-call)
                     "This tool requires your permission before it can run."))
           (buffer (monke-auth--ensure-session-buffer session)))
      ;; Respect the configured session display backend so that authorization
      ;; banners appear in whatever layout the user has chosen (window, side
      ;; window, posframe, etc.).
      (funcall monke-session-display-function session)
      (monke-ui-render-system-message
       buffer
       (format "Authorization required for %s:\n%s" label text))
      (when options
        (monke-ui-render-system-message
         buffer
         (format "Available options: %s"
                 (mapconcat (lambda (opt)
                              (plist-get opt :name))
                            options
                            ", ")))))))

(defun monke-auth--render-decision-banner (session option)
  "Render an inline banner for chosen OPTION in SESSION."
  (when (and session option)
    (let* ((buffer (monke-auth--ensure-session-buffer session))
           (name (plist-get option :name))
           (kind (monke-auth--kind-symbol (plist-get option :kind)))
           (desc (monke-auth--kind-description kind)))
      (monke-ui-render-system-message
       buffer
       (format "User selected: %s%s"
               (or name "Unknown option")
               (if desc
                   (format " (%s)" desc)
                 ""))))))

;;; Default prompt implementation

(defun monke-auth--prompt-minibuffer (session tool-call options _meta)
  "Default minibuffer-based permission prompt.

SESSION is the `monke-session' instance, TOOL-CALL is the ACP
ToolCallUpdate plist, OPTIONS is the normalized list of option
plists, and _META is currently ignored.

Returns the selected option plist, or nil if the request was
cancelled."
  (cond
   (noninteractive
    (message "Monke: permission request in batch mode; cancelling")
    nil)
   (t
    (let* ((choices (monke-auth--make-choice-pairs options)))
      (when (null choices)
        (message "Monke: permission request with no usable options; cancelling")
        (cl-return-from monke-auth--prompt-minibuffer nil))
      (monke-auth--render-request-banner session tool-call options)
      (let* ((label (monke-auth--tool-label tool-call))
             (prompt (format "Monke authorization for %s: " label))
             (display-names (mapcar #'car choices))
             (selection
              (condition-case nil
                  (completing-read prompt display-names nil t)
                (quit nil)))
             (chosen (cdr (assoc selection choices))))
        (when chosen
          (monke-auth--render-decision-banner session chosen))
        chosen)))))

;;; Public entrypoint

(defun monke-auth-handle-request (session tool-call options meta)
  "Handle a permission request for TOOL-CALL using OPTIONS.

SESSION is the `monke-session' associated with the request or nil
when not found.  TOOL-CALL, OPTIONS, and META are the decoded ACP
request fields."
  (let* ((normalized-options (monke-auth--normalize-options options))
         (prompt-fn (or monke-auth-prompt-function
                        #'monke-auth--prompt-minibuffer))
         (selected (and normalized-options
                        (funcall prompt-fn
                                 session
                                 tool-call
                                 normalized-options
                                 meta))))
    (if (and selected
             (stringp (plist-get selected :optionId)))
        ;; User selected one of the options; echo back the opaque id.
        (list :outcome (list :outcome "selected"
                             :optionId (plist-get selected :optionId)))
      ;; User cancelled the prompt, or no valid options were available.
      (list :outcome (list :outcome "cancelled")))))

(provide 'monke-auth)

;;; monke-auth.el ends here
