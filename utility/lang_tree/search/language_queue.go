package search

// https://reintech.io/blog/breadth-first-search-algorithm-in-go

type languageNode struct {
	Lang  *Language
	Depth int
}

type languageQueue struct {
	items []*languageNode
}

func (q *languageQueue) IsEmpty() bool {
	return len(q.items) == 0
}

func (q *languageQueue) Size() int {
	return len(q.items)
}

func (q *languageQueue) Enqueue(lang *Language, depth int) {
	q.items = append(q.items, &languageNode{Lang: lang, Depth: depth})
}

func (q *languageQueue) Dequeue() *languageNode {
	if q.IsEmpty() {
		return nil
	} else {
		lang := q.items[0]
		q.items = q.items[1:]
		return lang
	}
}
