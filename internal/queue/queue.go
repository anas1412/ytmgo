package queue

import (
	"math/rand"
	"sync"
)

type Track struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Artist         string `json:"artist"`
	Album          string `json:"album,omitempty"`
	Duration       string `json:"duration"`
	DurationSec    int    `json:"duration_sec"`
	FilePath       string `json:"file_path"`
	Downloaded     bool   `json:"downloaded"`
	URL            string `json:"url"`
	CoverURL       string `json:"cover_url"`
	AlbumBrowseID  string `json:"album_browse_id,omitempty"`
	ArtistBrowseID string `json:"artist_browse_id,omitempty"`
}

func (t Track) PlayURL() string {
	if t.Downloaded && t.FilePath != "" {
		return t.FilePath
	}
	return t.URL
}

type Queue struct {
	mu           sync.RWMutex
	tracks       []Track
	currentIndex int
	shuffle      bool
	repeat       bool
	repeatAll    bool
	shuffleOrder []int
	added        int
	addedFor     int
}

func New() *Queue {
	return &Queue{currentIndex: -1}
}

func (q *Queue) Add(t Track) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tracks = append(q.tracks, t)
	if q.shuffle {
		q.rebuildShuffleOrder()
	}
}

func (q *Queue) AddNext(t Track) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.currentIndex < 0 || q.currentIndex >= len(q.tracks) {
		q.tracks = append(q.tracks, t)
		if q.shuffle {
			q.shuffleOrder = append(q.shuffleOrder, len(q.tracks)-1)
		}
		return len(q.tracks) - 1
	}
	if q.addedFor != q.currentIndex {
		q.added, q.addedFor = 0, q.currentIndex
	}
	at := min(q.currentIndex+1+q.added, len(q.tracks))
	q.tracks = append(q.tracks[:at], append([]Track{t}, q.tracks[at:]...)...)
	q.added++
	if q.shuffle && len(q.shuffleOrder) > 0 {
		pos := 0
		for i, ti := range q.shuffleOrder {
			if ti >= at {
				q.shuffleOrder[i]++
			}
			if ti == q.currentIndex {
				pos = i
			}
		}
		slot := min(pos+q.added, len(q.shuffleOrder))
		q.shuffleOrder = append(q.shuffleOrder[:slot], append([]int{at}, q.shuffleOrder[slot:]...)...)
	}
	return at
}

func (q *Queue) Order() (current int, next, played []int) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	order := q.shuffleOrder
	if !q.shuffle || len(order) != len(q.tracks) {
		order = make([]int, len(q.tracks))
		for i := range order {
			order[i] = i
		}
	}
	pos := -1
	for i, ti := range order {
		if ti == q.currentIndex {
			pos = i
		}
	}
	if pos < 0 {
		return -1, append([]int{}, order...), []int{}
	}
	return q.currentIndex, append([]int{}, order[pos+1:]...), append([]int{}, order[:pos]...)
}

func (q *Queue) AddFront(t Track) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tracks = append([]Track{t}, q.tracks...)
	if q.currentIndex >= 0 {
		q.currentIndex++
	}
	if q.shuffle {
		q.rebuildShuffleOrder()
	}
}

func (q *Queue) Remove(index int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if index < 0 || index >= len(q.tracks) {
		return false
	}
	q.tracks = append(q.tracks[:index], q.tracks[index+1:]...)
	if q.currentIndex > index {
		q.currentIndex--
	} else if q.currentIndex == index {
		if q.currentIndex >= len(q.tracks) {
			q.currentIndex = len(q.tracks) - 1
		}
	}
	if q.shuffle {
		q.rebuildShuffleOrder()
	}
	return true
}

func (q *Queue) MoveUp(index int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if index <= 0 || index >= len(q.tracks) {
		return
	}
	q.tracks[index], q.tracks[index-1] = q.tracks[index-1], q.tracks[index]
	if q.currentIndex == index {
		q.currentIndex--
	} else if q.currentIndex == index-1 {
		q.currentIndex++
	}
}

func (q *Queue) MoveDown(index int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if index < 0 || index >= len(q.tracks)-1 {
		return
	}
	q.tracks[index], q.tracks[index+1] = q.tracks[index+1], q.tracks[index]
	if q.currentIndex == index {
		q.currentIndex++
	} else if q.currentIndex == index+1 {
		q.currentIndex--
	}
}

func (q *Queue) Clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tracks = nil
	q.currentIndex = -1
	q.shuffleOrder = nil
}

func (q *Queue) Tracks() []Track {
	q.mu.RLock()
	defer q.mu.RUnlock()
	cp := make([]Track, len(q.tracks))
	copy(cp, q.tracks)
	return cp
}

func (q *Queue) Current() (Track, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.currentIndex < 0 || q.currentIndex >= len(q.tracks) {
		return Track{}, false
	}
	return q.tracks[q.currentIndex], true
}

func (q *Queue) CurrentIndex() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.currentIndex
}

func (q *Queue) SetCurrentIndex(i int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if i >= 0 && i < len(q.tracks) {
		q.currentIndex = i
	}
}

func (q *Queue) Next() (Track, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.tracks) == 0 {
		return Track{}, false
	}
	if q.repeat && q.currentIndex >= 0 {
		return q.tracks[q.currentIndex], true
	}
	return q.advanceLocked()
}

func (q *Queue) Skip() (Track, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.tracks) == 0 {
		return Track{}, false
	}
	return q.advanceLocked()
}

func (q *Queue) advanceLocked() (Track, bool) {
	if q.shuffle && len(q.shuffleOrder) > 0 {
		for si, ti := range q.shuffleOrder {
			if ti == q.currentIndex {
				next := si + 1
				if next >= len(q.shuffleOrder) {
					if q.repeatAll {
						next = 0
					} else {
						return Track{}, false
					}
				}
				q.currentIndex = q.shuffleOrder[next]
				return q.tracks[q.currentIndex], true
			}
		}
		q.currentIndex = q.shuffleOrder[0]
		return q.tracks[q.currentIndex], true
	}
	next := q.currentIndex + 1
	if next >= len(q.tracks) {
		if q.repeatAll {
			next = 0
		} else {
			return Track{}, false
		}
	}
	q.currentIndex = next
	return q.tracks[q.currentIndex], true
}

func (q *Queue) Prev() (Track, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.tracks) == 0 {
		return Track{}, false
	}
	if q.shuffle && len(q.shuffleOrder) > 0 {
		for si, ti := range q.shuffleOrder {
			if ti == q.currentIndex {
				prev := si - 1
				if prev < 0 {
					if q.repeatAll {
						prev = len(q.shuffleOrder) - 1
					} else {
						prev = 0
					}
				}
				q.currentIndex = q.shuffleOrder[prev]
				return q.tracks[q.currentIndex], true
			}
		}
		q.currentIndex = q.shuffleOrder[0]
		return q.tracks[q.currentIndex], true
	}
	prev := q.currentIndex - 1
	if prev < 0 {
		if q.repeatAll {
			prev = len(q.tracks) - 1
		} else {
			prev = 0
		}
	}
	q.currentIndex = prev
	return q.tracks[q.currentIndex], true
}

func (q *Queue) Len() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return len(q.tracks)
}

func (q *Queue) ToggleShuffle() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.shuffle = !q.shuffle
	if q.shuffle {
		q.rebuildShuffleOrder()
	}
	return q.shuffle
}

func (q *Queue) ToggleRepeat() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.repeat = !q.repeat
	return q.repeat
}

func (q *Queue) ToggleRepeatAll() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.repeatAll = !q.repeatAll
	return q.repeatAll
}

func (q *Queue) IsShuffle() bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.shuffle
}

func (q *Queue) IsRepeat() bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.repeat
}

func (q *Queue) IsRepeatAll() bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.repeatAll
}

func (q *Queue) UpdateTrack(id string, fn func(*Track)) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range q.tracks {
		if q.tracks[i].ID == id {
			fn(&q.tracks[i])
			return
		}
	}
}

func (q *Queue) UpdateTrackByMatch(target string, keyFn func(Track) string, fn func(*Track)) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range q.tracks {
		if keyFn(q.tracks[i]) == target {
			fn(&q.tracks[i])
			return true
		}
	}
	return false
}

func (q *Queue) LoadData(tracks []Track, shuffle, repeat, repeatAll bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tracks = tracks
	q.currentIndex = -1
	q.shuffle = shuffle
	q.repeat = repeat
	q.repeatAll = repeatAll
	if q.shuffle && len(q.tracks) > 0 {
		q.rebuildShuffleOrder()
	}
	if q.tracks == nil {
		q.tracks = []Track{}
	}
}

func (q *Queue) IsLastTrack() bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if len(q.tracks) == 0 || q.currentIndex < 0 {
		return false
	}
	if q.repeat || q.repeatAll {
		return false
	}
	if q.shuffle && len(q.shuffleOrder) > 0 {
		for si, ti := range q.shuffleOrder {
			if ti == q.currentIndex {
				return si >= len(q.shuffleOrder)-1
			}
		}
		return false
	}
	return q.currentIndex >= len(q.tracks)-1
}

func (q *Queue) PeekNext() (Track, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if len(q.tracks) == 0 || q.currentIndex < 0 {
		return Track{}, false
	}
	if q.repeat {
		return Track{}, false
	}

	var nextIdx int
	if q.shuffle && len(q.shuffleOrder) > 0 {
		for si, ti := range q.shuffleOrder {
			if ti == q.currentIndex {
				next := si + 1
				if next >= len(q.shuffleOrder) {
					if q.repeatAll {
						next = 0
					} else {
						return Track{}, false
					}
				}
				nextIdx = q.shuffleOrder[next]
				goto found
			}
		}
		return Track{}, false
	}

	nextIdx = q.currentIndex + 1
	if nextIdx >= len(q.tracks) {
		if q.repeatAll {
			nextIdx = 0
		} else {
			return Track{}, false
		}
	}

found:
	return q.tracks[nextIdx], true
}

func (q *Queue) rebuildShuffleOrder() {
	n := len(q.tracks)
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	rand.Shuffle(n, func(i, j int) { order[i], order[j] = order[j], order[i] })
	q.shuffleOrder = order
}
