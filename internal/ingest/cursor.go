package ingest

type Cursor struct {
	Current uint64
}

func (c *Cursor) Next() uint64 {
	c.Current++
	return c.Current
}
