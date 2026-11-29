package i18n

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/oioio-space/inkwell/internal/store"
)

// System is the choice that follows the system's languages (« Langue du système », the default).
const System = "system"

// ChoiceFile is where the person's choice is kept, in the profile folder (INKWELL_HOME), per device (rule L-5).
const ChoiceFile = "language.json"

// State is the language as the webview sees it: the choice, the system's answer, the offered languages, and the
// answer in force with its direction and its chain (rules L-3, L-6, L-7).
type State struct {
	Choice  string   `json:"choice"`
	System  string   `json:"system"`
	Offered []string `json:"offered"`
	Lang    string   `json:"lang"`
	Dir     string   `json:"dir"`
	Chain   []string `json:"chain"`
	// Version rises with each choice, under the language's lock: windows told in any order keep the newest (L-7).
	Version uint64 `json:"version"`
}

// Language is the interface language of this process: the catalogs, the system's list and the person's choice.
// It is safe for concurrent use.
type Language struct {
	cat  *Catalogs
	home string // the profile folder; "" keeps the choice in memory only
	log  *slog.Logger

	mu      sync.Mutex // the choice, the system's list and the write of ChoiceFile (two windows choosing at once)
	system  []string
	choice  string
	version uint64 // raised by each choice, under mu
}

// New returns the language for the catalogs cat, the system's list system ([Preferred]) and the choice kept in the
// profile folder home. An unreadable file, an unknown value or a language no longer offered read as [System]
// (rule L-5), logged.
func New(cat *Catalogs, system []string, home string, log *slog.Logger) *Language {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	l := &Language{cat: cat, home: home, log: log, system: system, choice: System}
	if home == "" {
		return l
	}
	b, err := os.ReadFile(filepath.Join(home, ChoiceFile)) // #nosec G304 -- the user's own profile folder.
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		log.Warn("reading the interface language", "err", err)
	default:
		var f choiceFile
		if err := json.Unmarshal(b, &f); err != nil || !l.valid(f.Choice) {
			log.Warn("the interface language kept is not offered, following the system", "choice", f.Choice, "err", err)
		} else {
			l.choice = f.Choice
		}
	}
	return l
}

type choiceFile struct {
	Choice string `json:"choice"`
}

func (l *Language) valid(choice string) bool { return choice == System || l.cat.Has(choice) }

// State returns the language in force.
func (l *Language) State() State {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stateLocked()
}

func (l *Language) stateLocked() State {
	system := l.cat.Negotiate(l.system)
	lang := system
	if l.choice != System {
		lang = l.choice
	}
	return State{
		Choice:  l.choice,
		System:  system,
		Offered: l.cat.Offered(),
		Lang:    lang,
		Dir:     Dir(lang),
		Chain:   l.cat.Chain(lang),
		Version: l.version,
	}
}

// Set makes choice ([System] or an offered tag) the language in force and keeps it in the profile folder,
// written atomically and private to the user (rule L-5). An unknown choice is a [CodeUnknownLanguage] error.
func (l *Language) Set(choice string) (State, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.valid(choice) {
		return l.stateLocked(), &Error{Code: CodeUnknownLanguage, Args: map[string]string{"choice": choice}}
	}
	if l.home != "" {
		if err := l.write(choice); err != nil {
			return l.stateLocked(), Coded(CodeInternal, err)
		}
	}
	l.choice = choice
	l.version++
	return l.stateLocked(), nil
}

func (l *Language) write(choice string) error {
	root, err := os.OpenRoot(l.home)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	b, _ := json.Marshal(choiceFile{Choice: choice})
	return store.WriteAtomic(root, ChoiceFile, b, 0o600)
}

// SetSystem replaces the system's list: the server build of the end-to-end tests gives each page request's
// Accept-Language (rule L-1); the desktop never calls it.
func (l *Language) SetSystem(prefs []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.system = slices.Clone(prefs)
}

// Text returns the native.* message key in the language in force, its {$name} placeholders filled from args and
// isolated (rule L-10). A missing key or argument is a defect: logged, and the key is shown.
func (l *Language) Text(key string, args map[string]string) string {
	st := l.State()
	src, ok := l.cat.Message(st.Chain, key)
	if !ok {
		l.log.Error("no message", "key", key)
		return key
	}
	parts, err := parseSimple(src)
	if err == nil {
		var s string
		if s, err = format(parts, args, st.Dir); err == nil {
			return s
		}
	}
	l.log.Error("formatting a message", "key", key, "err", err)
	return key
}
