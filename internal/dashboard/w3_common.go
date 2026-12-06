package dashboard

// Message is the schema-decoded representation of a protobuf message:
// values keyed by proto field name with JSON-friendly Go values.
type Message = map[string]any
