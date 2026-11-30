package declfileschema

type StreamConsumerMetadata struct {
	Name string `json:"name"`
}

type StreamMetadata struct {
	Consumers []StreamConsumerMetadata `json:"consumers"`
}

type Metadata struct {
	Stream StreamMetadata `json:"stream"`
}

type Input struct {
	Detail inputDetail
}

type inputDetail struct{}

type Output struct {
	Detail outputDetail
}

type outputDetail struct{}

type movableDetail struct { // want "type movableDetail is used only by metadata_reader.go"
	Parent *movableRoot
}

type movableRoot struct { // want "type movableRoot is used only by metadata_reader.go"
	Detail movableDetail
}

type BodyOnly struct { // want "type BodyOnly is used only by metadata_reader.go"
	Detail bodyDetail
}

type bodyDetail struct{} // want "type bodyDetail is used only by metadata_reader.go"

type PrivateResult struct { // want "type PrivateResult is used only by metadata_reader.go"
	Detail privateDetail
}

type privateDetail struct{} // want "type privateDetail is used only by metadata_reader.go"

type UnusedContainer struct {
	Detail retainedDetail
}

type retainedDetail struct{}

type Shared struct {
	Detail sharedDetail
}

type sharedDetail struct{}

type Unrelated struct{} // want "type Unrelated is used only by metadata_reader.go"
