;;; jsonrpc-ndjson.el --- line-delimited (NDJSON) transport for jsonrpc.el -*- lexical-binding: t; -*-

(require 'jsonrpc)
(require 'json)

;; A thin NDJSON transport on top of `jsonrpc-process-connection'.
;;
;; Emacs' built-in `jsonrpc-process-connection' assumes HTTP-like
;; `Content-Length' framing. ACP/Monke use newline-delimited JSON on
;; stdio instead, so this connection only overrides the framing layer
;; (process filter + send) and leaves lifecycle and higher-level logic
;; to the stock implementation.

(defclass jsonrpc-ndjson-connection (jsonrpc-process-connection)
  ()
  :documentation "JSON-RPC connection using newline-delimited JSON framing.")

;; Helper: parse JSON to plist, compatible with older Emacsen.
(defun jsonrpc--ndjson-parse-line (s)
  (if (fboundp 'json-parse-string)
      (json-parse-string s :object-type 'plist :null-object nil :false-object :json-false)
    (with-temp-buffer
      (let ((json-object-type 'plist))
        (insert s)
        (goto-char (point-min))
        (require 'json)
        (json-read)))))

(defun jsonrpc--ndjson-filter (proc chunk)
  "Process NDJSON-encoded CHUNK arriving on PROC.
Accumulates partial lines and dispatches complete JSON objects to
`jsonrpc-connection-receive'."
  (let* ((conn (process-get proc 'jsonrpc-connection))
         (residual (or (process-get proc 'jsonrpc-ndjson-residual) "")))
    (setq residual (concat residual chunk))
    (let* ((parts (split-string residual "\n"))
           (complete (butlast parts))
           (tail (car (last parts))))
      (process-put proc 'jsonrpc-ndjson-residual
                   (if (string-suffix-p "\n" residual) "" tail))
      (dolist (line complete)
        (when (string-match-p "[^ \t\r]" line)
          (let ((msg-plist (condition-case _
                               (jsonrpc--ndjson-parse-line line)
                             (error nil))))
            (when msg-plist
              (setq msg-plist (plist-put msg-plist :jsonrpc-json line))
              (let ((timer (timer-create)))
                (timer-set-time timer (current-time))
                (timer-set-function
                 timer
                 (lambda (c m)
                   (with-temp-buffer
                     (jsonrpc-connection-receive c m)))
                 (list conn msg-plist))
                (timer-activate timer)))))))))

(cl-defmethod initialize-instance :after
  ((conn jsonrpc-ndjson-connection) _slots)
  "Install NDJSON framing filter on the underlying process."
  (let ((proc (jsonrpc--process conn)))
    (process-put proc 'jsonrpc-connection conn)
    (set-process-filter proc #'jsonrpc--ndjson-filter)))

(cl-defmethod jsonrpc-connection-send ((connection jsonrpc-ndjson-connection)
                                       &rest args
                                       &key id method _params (_result nil result-p) error _partial)
  "Send a JSON-RPC message over NDJSON framing.
Messages are emitted as a single JSON object followed by a newline,
with no HTTP-style headers."
  (when method
    (setq args (plist-put args :method
                          (cond ((keywordp method) (substring (symbol-name method) 1))
                                ((symbolp method)  (symbol-name method))
                                ((stringp method)  method)
                                (t (error "[jsonrpc] invalid method %s" method))))))
  (let* ((kind (cond ((or result-p error) 'reply) (id 'request) (method 'notification)))
         (converted (jsonrpc-convert-to-endpoint connection args kind))
         (json (jsonrpc--json-encode converted)))
    (process-send-string (jsonrpc--process connection) (concat json "\n"))
    (jsonrpc--event connection 'client
                    :json json :kind kind :message args :foreign-message converted)))

(provide 'jsonrpc-ndjson)
