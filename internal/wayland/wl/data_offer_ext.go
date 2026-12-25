package wl

// Reject sends wl_data_offer.accept(serial, NULL) to decline the offer.
// PutString("") would encode a non-NULL empty string (length 1 + NUL), whereas
// the Wayland wire protocol encodes a NULL string as length uint32(0).
func (p *DataOffer) Reject(serial uint32) error {
	return p.Context().SendRequest(p, 0, serial, uint32(0))
}
