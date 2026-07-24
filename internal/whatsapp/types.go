package whatsapp

// InboundPayload models the subset of the WhatsApp Cloud API webhook
// payload this service cares about.
// https://developers.facebook.com/docs/whatsapp/cloud-api/webhooks/payload-examples
type InboundPayload struct {
	Entry []struct {
		Changes []struct {
			Value struct {
				Messages []InboundMessage `json:"messages"`
				Contacts []struct {
					WaID string `json:"wa_id"`
				} `json:"contacts"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

type InboundMessage struct {
	From string `json:"from"` // sender phone number, no leading '+'
	ID   string `json:"id"`
	Type string `json:"type"` // "text", "interactive", ...
	Text struct {
		Body string `json:"body"`
	} `json:"text"`
	Interactive struct {
		Type      string `json:"type"` // "list_reply", "button_reply"
		ListReply struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"list_reply"`
		ButtonReply struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"button_reply"`
	} `json:"interactive"`
}

// Messages flattens every inbound message across the entry/changes tree
// into a single slice for easy iteration.
func (p InboundPayload) Messages() []InboundMessage {
	var out []InboundMessage
	for _, e := range p.Entry {
		for _, c := range e.Changes {
			out = append(out, c.Value.Messages...)
		}
	}
	return out
}
