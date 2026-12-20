// The local certificate authority's key in the Secure Enclave, and this
// Mac's Bonjour name (TODO item 95); see enclave.m.

// lsl_enclave_public writes the public key (65 bytes, X9.63 uncompressed)
// of the key tagged tag, in the keychain access group group, into out,
// making the key first if make is set and there's none. It returns 0;
// errSecItemNotFound if there's none and make isn't set; or another
// OSStatus, with *err set to a message the caller must free().
int lsl_enclave_public(const char *group, const char *tag, int make, unsigned char *out, char **err);

// lsl_enclave_sign signs a 32-byte SHA-256 digest with that key, writing
// an ASN.1 DER ECDSA signature (at most 72 bytes) into sig and its length
// into *sig_len. It returns 0, or an OSStatus with *err as above.
int lsl_enclave_sign(const char *group, const char *tag, const unsigned char *digest, unsigned char *sig, int *sig_len, char **err);

// lsl_enclave_delete deletes the key; 0 if it's gone or was never there.
int lsl_enclave_delete(const char *group, const char *tag);

// lsl_local_host_name returns this Mac's Bonjour name, without ".local",
// for the caller to free(); NULL if it has none.
char *lsl_local_host_name(void);
