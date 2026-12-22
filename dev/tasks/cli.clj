(ns tasks.cli)

(defn no-args! [opts]
  (when (or (seq opts) (seq (get-in (meta opts) [:org.babashka/cli :args])))
    (throw (ex-info "This task takes no arguments." {:babashka/exit 2}))))

;; Collect repeated options with :coerce [:string] so a later value can't silently win.
(defn single [opts option]
  (when (or (< 1 (count (option opts))) (seq (get-in (meta opts) [:org.babashka/cli :args])))
    (throw (ex-info (str "Specify --" (name option) " at most once and omit positional arguments.")
                    {:babashka/exit 2})))
  (first (option opts)))
