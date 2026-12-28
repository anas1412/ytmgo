package tui

import "slices"

func (m Model) queueOrder() (order []int, live int) {
	cur, next, played := m.queue.Order()
	if cur >= 0 {
		order = append(order, cur)
	}
	order = append(order, next...)
	live = len(order)
	for _, p := range slices.Backward(played) {
		order = append(order, p)
	}
	return order, live
}

func (m Model) queueIndexAt(pos int) int {
	order, _ := m.queueOrder()
	if pos < 0 || pos >= len(order) {
		return -1
	}
	return order[pos]
}

func (m Model) queuePlaceOf(i int) int {
	order, _ := m.queueOrder()
	for pos, at := range order {
		if at == i {
			return pos
		}
	}
	return 0
}

func (m Model) selectedQueueIndex() int {
	return m.queueIndexAt(m.queueCursor)
}
