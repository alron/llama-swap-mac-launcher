// Trusting the app's local certificate authority on this Mac (TODO item
// 95); see trust.m.

// lsl_authority_trusted reports whether this Mac trusts the certificate in
// the PEM file at path: 1 if the user or an administrator set it trusted,
// 0 if not, -1 if the file doesn't read.
int lsl_authority_trusted(const char *path);

// lsl_trust_authority trusts the certificate in the PEM file at path for
// websites (the SSL policy), in the user's own trust settings, or with
// trust 0 removes that; macOS asks for the user's password either way.
// Blocks until it's done, so call it off the main thread. It returns NULL,
// or a message the caller must free(); "" if the user cancelled.
char *lsl_trust_authority(const char *path, int trust);
