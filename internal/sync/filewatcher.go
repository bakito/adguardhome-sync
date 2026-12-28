package sync

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"go.uber.org/zap"

	"github.com/bakito/adguardhome-sync/internal/log"
)

// FileWatcher monitors a file for changes and triggers a callback with debounce.
type FileWatcher struct {
	watcher  *fsnotify.Watcher
	path     string
	debounce time.Duration
	onChange func()
	stopOnce sync.Once
	stopped  chan struct{}
	l        *zap.SugaredLogger
}

// NewFileWatcher creates a new file watcher for the given path.
// The onChange callback runs after the debounce period. Changes during a
// callback are coalesced into a single follow-up once it returns.
func NewFileWatcher(path string, debounce time.Duration, onChange func()) (*FileWatcher, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("creating file watcher: %w", err)
	}

	return &FileWatcher{
		watcher:  watcher,
		path:     filepath.Clean(path),
		debounce: debounce,
		onChange: onChange,
		stopped:  make(chan struct{}),
		l:        log.GetLogger("filewatcher").With("file", path),
	}, nil
}

// Start begins watching the file for changes. It blocks until Stop is called.
// If the path is a file or symlink, it watches the parent directory to handle
// Kubernetes ConfigMap updates that remove and recreate the file.
// If the path is a symlink, it also watches the target file's parent directory.
func (fw *FileWatcher) Start() error {
	fw.l.Info("starting file watcher")

	// Watch the parent directory if the path is a file or symlink, to handle
	// ConfigMap updates that remove and recreate the file (common in Kubernetes).
	// Use Lstat to detect symlinks without following them.
	watchPath := fw.path
	var symlinkTarget string
	if info, err := os.Lstat(fw.path); err == nil && !info.IsDir() {
		watchPath = filepath.Dir(fw.path)
		// If it's a symlink, also watch the target file
		if info.Mode()&os.ModeSymlink != 0 {
			if target, err := os.Readlink(fw.path); err == nil {
				// Resolve relative symlinks
				if !filepath.IsAbs(target) {
					target = filepath.Join(filepath.Dir(fw.path), target)
				}
				symlinkTarget = filepath.Clean(target)
			}
		}
	}

	err := fw.watcher.Add(watchPath)
	if err != nil {
		return fmt.Errorf("adding to watcher: %w", err)
	}

	// If watching a symlink, also watch the target's parent directory
	var targetWatchPath string
	if symlinkTarget != "" {
		targetWatchPath = filepath.Dir(symlinkTarget)
		if targetWatchPath != watchPath {
			if err := fw.watcher.Add(targetWatchPath); err != nil {
				fw.l.With("target", symlinkTarget, "error", err).Warn("failed to watch symlink target")
			}
		}
	}

	if symlinkTarget != "" {
		fw.l.With("watch", watchPath, "target", symlinkTarget, "targetWatch", targetWatchPath, "debounce", fw.debounce).
			Info("watching file for changes")
	} else {
		fw.l.With("watch", watchPath, "debounce", fw.debounce).Info("watching file for changes")
	}

	fw.watch(watchPath, symlinkTarget, targetWatchPath)
	return nil
}

func (fw *FileWatcher) watch(watchPath, symlinkTarget, targetWatchPath string) {
	// Only the event loop resets and consumes the debounce timer.
	timer := time.NewTimer(fw.debounce)
	timer.Stop()
	defer timer.Stop()

	trigger := timer.C
	var finished <-chan struct{}
	for {
		select {
		case <-fw.stopped:
			fw.l.Info("file watcher stopped")
			return
		case <-trigger:
			// Keep reading events during a sync. A pending change can trigger
			// one follow-up once both the sync and the debounce period finish.
			fw.l.Info("file change debounce elapsed, triggering sync")
			trigger = nil
			done := make(chan struct{})
			finished = done
			go func() {
				defer close(done)
				// Stop may have raced with the timer firing.
				select {
				case <-fw.stopped:
					return
				default:
					fw.onChange()
				}
			}()
		case <-finished:
			finished = nil
			trigger = timer.C
		case event, ok := <-fw.watcher.Events:
			if !ok {
				return
			}
			// If watching a directory, only trigger for events matching the watched file
			// or its symlink target. When watching a symlink target's parent directory,
			// accept any event, as Kubernetes atomic writes (temp file + RENAME) may
			// fire events for temporary filenames that still affect the watched file.
			// Also accept events in the symlink's parent directory (watchPath), since
			// kubelet may create temp files there during atomic symlink replacement.
			if watchPath != fw.path {
				eventDir := filepath.Dir(event.Name)
				if event.Name != fw.path && event.Name != symlinkTarget && eventDir != targetWatchPath &&
					eventDir != watchPath {
					fw.l.With("event", event.Name, "operation", event.Op).Debug("ignoring event for unrelated path")
					continue
				}
			}
			// Accept all event types to handle Kubernetes ConfigMap updates
			// that remove and recreate files (REMOVE + CREATE) instead of writing in-place.
			if event.Op != 0 {
				fw.l.With("event", event.Name, "operation", event.Op).Debug("file changed")
				timer.Reset(fw.debounce)
			}
		case err, ok := <-fw.watcher.Errors:
			if !ok {
				return
			}
			fw.l.With("error", err).Error("file watcher error")
		}
	}
}

// Stop discards pending changes without interrupting an active callback.
func (fw *FileWatcher) Stop() {
	fw.stopOnce.Do(func() {
		close(fw.stopped)
		fw.watcher.Close()
	})
}
