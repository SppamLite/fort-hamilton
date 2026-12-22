(ns tasks.apt-index
  (:require [babashka.fs :as fs]
            [babashka.process :refer [shell]]
            [clojure.string :as str])
  (:import [java.time Duration Instant OffsetDateTime]
           [java.time.format DateTimeFormatter DateTimeParseException ResolverStyle]))

(defn- exactly-one [label values]
  (when-not (= 1 (count values))
    (throw (ex-info (str "expected exactly one " label) {})))
  (first values))

(defn- source []
  (let [text (slurp "docs/fort-hamilton.sources" :encoding "US-ASCII")
        [fields & blocks] (str/split text #"(?m)^Signed-By:\r?\n" -1)
        armor (exactly-one "Signed-By field" blocks)
        uris (map second (re-seq #"(?m)^URIs: (.*)$" fields))]
    {:uri (exactly-one "URIs field" uris)
     :armor (str/replace armor #"(?m)^ (?:\.$)?" "")}))

(defn- signed-release []
  (let [{:keys [uri armor]} (source)]
    (fs/with-temp-dir [work]
      (let [keyring (str (fs/absolutize (fs/path work "cloudsmith.gpg")))]
        (shell {:dir work :in armor} "gpg" "--no-options" "--batch" "--dearmor" "-o" keyring)
        (shell {:dir work} "curl" "-fsSL" "--proto" "=https" "--max-time" "60"
               "-o" "InRelease" (str uri "/dists/trixie/InRelease"))
        ;; gpgv can emit plaintext before it reports a bad signature. Wait for success.
        (:out (shell {:dir work :out :string} "gpgv" "--keyring" keyring
                     "--output" "-" "InRelease"))))))

(def ^:private date-format
  (.withResolverStyle DateTimeFormatter/RFC_1123_DATE_TIME ResolverStyle/STRICT))

(defn- signed-date [release]
  (let [fields (keep #(second (re-matches #"(?i)date:(.*)" %)) (str/split-lines release))
        value (str/trim (exactly-one "signed Date field" fields))]
    (when (re-find #"\d:\d\d(?:\s+-0000)?$" value)
      (throw (ex-info "signed Date has no time zone" {})))
    (try
      (.toInstant (OffsetDateTime/parse (str/replace value #"(?i) UTC$" " GMT") date-format))
      (catch DateTimeParseException _
        (throw (ex-info (str "invalid signed Date: " value) {}))))))

(defn- format-age [age]
  (let [days (Math/floorDiv (.getSeconds age) (long 86400))
        time (.minusDays age days)
        micros (quot (.getNano age) 1000)]
    (str (when-not (zero? days) (str days (if (= 1 (abs days)) " day, " " days, ")))
         (format "%d:%02d:%02d" (.toHours time) (.toMinutesPart time) (.toSecondsPart time))
         (when (pos? micros) (format ".%06d" micros)))))

(defn check-date [release now]
  (let [date (signed-date release)
        age (Duration/between date now)
        report (str "Signed trixie index: " (str/replace (str date) "Z" "+00:00")
                    ", age: " (format-age age))]
    (cond
      (neg? (.compareTo age (Duration/ofMinutes -5)))
      (throw (ex-info (str report " (more than five minutes in the future)") {}))
      (pos? (.compareTo age (Duration/ofDays 7)))
      (throw (ex-info (str report " (older than seven days)") {}))
      :else report)))

(defn run [_]
  (try
    (println (check-date (signed-release) (Instant/now)))
    (catch Exception e
      (let [{:keys [cmd exit]} (ex-data e)
            reason (if exit (str (first cmd) " exited with status " exit) (ex-message e))]
        (throw (ex-info (str "APT index check failed: " reason) {:babashka/exit 1} e))))))
