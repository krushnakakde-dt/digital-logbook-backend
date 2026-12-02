package engine

// Strip drops forms and values the schema does not know, so stray keys never pile up.
// It keeps "totals" because Compute writes them.
func Strip(s Schema, data Data) Data {
	out := Data{}
	for _, f := range s.Forms {
		src := asMap(data[f.Code])
		dst := map[string]any{}
		keep := func(fields []Field, from map[string]any) map[string]any {
			m := map[string]any{}
			for _, fl := range fields {
				if v, ok := from[fl.Key]; ok {
					m[fl.Key] = v
				}
			}
			return m
		}
		hf := f.partFields(PartHeader)
		if f.Layout == LayoutHeader {
			out[f.Code] = keep(hf, src)
			continue
		}
		if f.hasHeader() {
			dst["header"] = keep(hf, asMap(src["header"]))
		}
		rf := f.partFields(f.rowPart())
		if f.isTable() {
			list := []any{}
			for _, r := range tableRows(src) {
				list = append(list, keep(rf, r))
			}
			dst["rows"] = list
		} else {
			rows := map[string]any{}
			for k, r := range matrixRows(f, src) {
				rows[k] = keep(rf, r)
			}
			dst["rows"] = rows
		}
		out[f.Code] = dst
	}
	return out
}
