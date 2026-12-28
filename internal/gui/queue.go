package gui

import (
	"errors"

	"ytmgo/internal/queue"
)

type QueueState struct {
	Tracks   []queue.Track `json:"tracks"`
	Current  int           `json:"current"`
	Shuffle  bool          `json:"shuffle"`
	Repeat   string        `json:"repeat"`
	Next     *queue.Track  `json:"next"`
	Upcoming []int         `json:"upcoming"`
	Played   []int         `json:"played"`
	Landed   int           `json:"landed"`
	Version  int           `json:"version"`
}

type Step struct {
	QueueState
	Moved bool `json:"moved"`
}

func (a *App) state() QueueState {
	repeat := "off"
	switch {
	case a.q.IsRepeat():
		repeat = "one"
	case a.q.IsRepeatAll():
		repeat = "all"
	}
	s := QueueState{Tracks: a.q.Tracks(), Current: a.q.CurrentIndex(), Shuffle: a.q.IsShuffle(), Repeat: repeat, Landed: -1, Version: a.qver}
	_, s.Upcoming, s.Played = a.q.Order()
	if next, ok := a.q.PeekNext(); ok {
		s.Next = &next
	}
	return s
}

func (a *App) changed() QueueState {
	a.qver++
	s := a.state()
	a.saveQueue(s.Tracks, s.Current, a.q.IsShuffle(), a.q.IsRepeat(), a.q.IsRepeatAll())
	return s
}

func (a *App) Queue() QueueState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state()
}

func (a *App) PlayNow(t queue.Track) QueueState {
	a.mu.Lock()
	defer a.mu.Unlock()
	tracks := a.q.Tracks()
	for i, have := range tracks {
		if have.ID == t.ID {
			a.q.SetCurrentIndex(i)
			return a.changed()
		}
	}
	at := a.q.CurrentIndex() + 1
	tracks = append(tracks[:at], append([]queue.Track{t}, tracks[at:]...)...)
	a.q.LoadData(tracks, a.q.IsShuffle(), a.q.IsRepeat(), a.q.IsRepeatAll())
	a.q.SetCurrentIndex(at)
	return a.changed()
}

func (a *App) Add(t queue.Track) QueueState {
	return a.AddAll([]queue.Track{t})
}

func (a *App) AddAll(ts []queue.Track) QueueState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.addAllLocked(ts)
}

func (a *App) addAllLocked(ts []queue.Track) QueueState {
	landed := -1
	for i, t := range ts {
		if at := a.q.AddNext(t); i == 0 {
			landed = at
		}
	}
	s := a.changed()
	s.Landed = landed
	return s
}

func (a *App) PlayAll(ts []queue.Track) QueueState {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.addAllLocked(ts)
	if len(ts) == 0 {
		return s
	}
	a.q.SetCurrentIndex(s.Landed)
	landed := s.Landed
	s = a.changed()
	s.Landed = landed
	return s
}

func (a *App) Jump(i int) QueueState {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.q.SetCurrentIndex(i)
	return a.changed()
}

func (a *App) Move(from, to int) QueueState {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.moveLocked(from, to) {
		return a.state()
	}
	return a.changed()
}

func (a *App) moveLocked(from, to int) bool {
	n := a.q.Len()
	if from < 0 || from >= n || to < 0 || to >= n || from == to {
		return false
	}
	for ; from < to; from++ {
		a.q.MoveDown(from)
	}
	for ; from > to; from-- {
		a.q.MoveUp(from)
	}
	return true
}

func (a *App) Insert(t queue.Track, at int) QueueState {
	a.mu.Lock()
	defer a.mu.Unlock()
	tracks := a.q.Tracks()
	at = min(max(at, 0), len(tracks))
	for i, have := range tracks {
		if have.ID == t.ID {
			if at > i {
				at--
			}
			a.moveLocked(i, min(at, len(tracks)-1))
			return a.changed()
		}
	}
	cur := a.q.CurrentIndex()
	tracks = append(tracks[:at], append([]queue.Track{t}, tracks[at:]...)...)
	a.q.LoadData(tracks, a.q.IsShuffle(), a.q.IsRepeat(), a.q.IsRepeatAll())
	if cur >= 0 {
		if at <= cur {
			cur++
		}
		a.q.SetCurrentIndex(cur)
	}
	return a.changed()
}

func (a *App) Remove(i int) QueueState {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.q.Remove(i)
	return a.changed()
}

func (a *App) Clear() QueueState {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.q.Clear()
	return a.changed()
}

func (a *App) Ended() Step {
	return a.step(a.q.Next)
}

func (a *App) Skip() Step {
	return a.step(a.q.Skip)
}

func (a *App) Back() Step {
	return a.step(a.q.Prev)
}

func (a *App) step(move func() (queue.Track, bool)) Step {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, moved := move()
	return Step{QueueState: a.changed(), Moved: moved}
}

func (a *App) ToggleShuffle() QueueState {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.q.ToggleShuffle()
	return a.changed()
}

func (a *App) CycleRepeat() QueueState {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.q.IsRepeat():
		a.q.ToggleRepeat()
		a.q.ToggleRepeatAll()
	case a.q.IsRepeatAll():
		a.q.ToggleRepeatAll()
	default:
		a.q.ToggleRepeat()
	}
	return a.changed()
}

func (a *App) Autoplay() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings.AutoplayEnabled
}

func (a *App) ToggleAutoplay() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.settings.AutoplayEnabled = !a.settings.AutoplayEnabled
	a.saveSettings(a.settings)
	return a.settings.AutoplayEnabled
}

func (a *App) AutoplayAdd() (QueueState, error) {
	seeds, err := a.seeds()
	if err != nil {
		return a.Queue(), problem(err)
	}
	if len(seeds) == 0 {
		return a.Queue(), problem(errNothingToGoOn)
	}
	results, err := a.recommend(autoplayAsk, seeds)
	if err != nil {
		return a.Queue(), problem(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	queued := map[string]bool{}
	for _, t := range a.q.Tracks() {
		queued[t.ID] = true
	}
	for _, r := range results {
		if !queued[r.ID] {
			a.q.Add(r.ToTrack())
			return a.changed(), nil
		}
	}
	return a.state(), problem(errNothingNew)
}

const autoplayAsk = 10

var (
	errNothingToGoOn = errors.New("autoplay: nothing has been played yet to base suggestions on")
	errNothingNew    = errors.New("autoplay: every suggestion is already in the queue")
)
