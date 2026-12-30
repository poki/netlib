package steps

import "github.com/cucumber/godog"

// tableHashes converts a Godog data table into row maps keyed by the header row.
func tableHashes(table *godog.Table) []map[string]string {
	if table == nil || len(table.Rows) == 0 {
		return nil
	}

	headers := table.Rows[0].Cells
	hashes := make([]map[string]string, 0, len(table.Rows)-1)
	for _, row := range table.Rows[1:] {
		hash := make(map[string]string, len(headers))
		for i, header := range headers {
			if i < len(row.Cells) {
				hash[header.Value] = row.Cells[i].Value
			} else {
				hash[header.Value] = ""
			}
		}
		hashes = append(hashes, hash)
	}
	return hashes
}

// rowsHash reads a two-column table as key/value arguments.
func rowsHash(table *godog.Table) map[string]string {
	values := make(map[string]string)
	if table == nil {
		return values
	}

	for _, row := range table.Rows {
		cells := row.Cells
		if len(cells) >= 2 {
			values[cells[0].Value] = cells[1].Value
		}
	}
	return values
}
