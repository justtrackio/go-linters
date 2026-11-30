package declfileschema

type splitChild struct { // want "type splitChild is used only by metadata_reader.go"
	Value string `json:"value"`
}
