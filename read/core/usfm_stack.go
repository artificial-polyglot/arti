package core

type stylePair struct {
	Style    string
	StyleNum string
	StyleEnd bool
}

func (s stylePair) String() string {
	if s.StyleEnd {
		return s.Style + s.StyleNum + "*"
	} else {
		return s.Style + s.StyleNum
	}
}

type usfmStack struct {
	items []stylePair
}

func (s *usfmStack) Push(style string, styleNum string, styleEnd bool) {
	s.items = append(s.items, stylePair{style, styleNum, styleEnd})
}

func (s *usfmStack) Pop() (stylePair, bool) {
	if len(s.items) == 0 {
		return stylePair{}, false
	}
	top := s.items[len(s.items)-1]
	s.items = s.items[:len(s.items)-1]
	return top, true
}

func (s *usfmStack) Peek() (stylePair, bool) {
	if len(s.items) == 0 {
		return stylePair{}, false
	}
	return s.items[len(s.items)-1], true
}

func (s *usfmStack) IsEmpty() bool {
	return len(s.items) == 0
}

func (s *usfmStack) Len() int {
	return len(s.items)
}
