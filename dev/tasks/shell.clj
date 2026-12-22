(ns tasks.shell
  (:require [babashka.fs :as fs]
            [babashka.process :refer [shell]]
            [tasks.tools :as tools]))

(defn scripts []
  (sort (map str (concat (fs/glob "examples" "*/*.sh")
                         (fs/glob "dev" "**.sh")
                         (fs/glob "internal/project/testdata/compose-argv" "*.sh")
                         ["internal/project/delegate.sh"]))))

(defn shfmt [mode]
  (apply shell (tools/install :shfmt) mode "-i" "4" "-ci" (scripts)))

(defn check []
  (let [lint (tools/install :shellcheck)]
    ;; The client supplies /etc/os-release and the caller opens /dev/tty before sudo.
    (shell lint "--norc" "-e" "SC1091,SC2024" "docs/install.sh")
    (apply shell lint "--norc" "-x" "-P" "SCRIPTDIR" (scripts))
    (shfmt "-d")))
