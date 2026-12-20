// Trusting the app's local certificate authority on this Mac (TODO item
// 95), for the Settings dialog's Trust on This Mac…: the authority's
// certificate goes in the login keychain, and is marked trusted, as a root,
// for websites only (the SSL policy), in the user's own trust settings,
// which is what Keychain Access's "Always Trust" does. macOS asks for the
// user's password before changing trust settings, and that prompt is the
// point: nothing the app runs can trust a certificate silently. The
// authority's own name constraints still limit it to this Mac's local
// names, whatever the trust settings say.
//
// These calls show no UI of the app's own (macOS's prompt is its own
// process's), so they run on any thread; lsl_trust_authority blocks while
// the prompt is up, so it's called off the main thread.

#import <Security/Security.h>

#include "common.h"
#include "trust.h"

// certificateAt reads the first certificate in a PEM file.
static SecCertificateRef certificateAt(const char *path) {
	NSString *pem = [NSString stringWithContentsOfFile:str(path) encoding:NSUTF8StringEncoding error:nil];
	NSRange begin = [pem rangeOfString:@"-----BEGIN CERTIFICATE-----"];
	NSRange end = [pem rangeOfString:@"-----END CERTIFICATE-----"];
	if (begin.location == NSNotFound || end.location == NSNotFound || end.location < NSMaxRange(begin)) {
		return NULL;
	}
	NSString *b64 = [pem substringWithRange:NSMakeRange(NSMaxRange(begin), end.location - NSMaxRange(begin))];
	NSData *der = [[NSData alloc] initWithBase64EncodedString:b64 options:NSDataBase64DecodingIgnoreUnknownCharacters];
	return der ? SecCertificateCreateWithData(NULL, (__bridge CFDataRef)der) : NULL;
}

int lsl_authority_trusted(const char *path) {
	SecCertificateRef cert = certificateAt(path);
	if (cert == NULL) {
		return -1;
	}
	int trusted = 0;
	for (int i = 0; i < 2 && !trusted; i++) {
		CFArrayRef settings = NULL;
		SecTrustSettingsDomain domain = i == 0 ? kSecTrustSettingsDomainUser : kSecTrustSettingsDomainAdmin;
		if (SecTrustSettingsCopyTrustSettings(cert, domain, &settings) == errSecSuccess) {
			trusted = 1; // the only settings the app sets trust it; anyone else's are theirs to judge
			if (settings) {
				CFRelease(settings);
			}
		}
	}
	CFRelease(cert);
	return trusted;
}

static char *message(OSStatus status, NSString *what) {
	if (status == errAuthorizationCanceled || status == errSecUserCanceled) {
		return strdup("");
	}
	NSString *m = (__bridge_transfer NSString *)SecCopyErrorMessageString(status, NULL);
	return strdup([NSString stringWithFormat:@"%@: %@ (%d)", what, m ?: @"unknown error", (int)status].UTF8String);
}

char *lsl_trust_authority(const char *path, int trust) {
	SecCertificateRef cert = certificateAt(path);
	if (cert == NULL) {
		return strdup("the authority's certificate doesn't read");
	}
	OSStatus status;
	char *result = NULL;
	if (trust) {
		// In the login keychain, where Keychain Access shows it.
		status = SecItemAdd((__bridge CFDictionaryRef) @{(id)kSecClass : (id)kSecClassCertificate, (id)kSecValueRef : (__bridge id)cert}, NULL);
		if (status != errSecSuccess && status != errSecDuplicateItem) {
			result = message(status, @"adding it to the login keychain");
		} else {
			SecPolicyRef ssl = SecPolicyCreateSSL(true, NULL);
			NSArray *settings = @[ @{
				(id)kSecTrustSettingsPolicy : (__bridge id)ssl,
				(id)kSecTrustSettingsResult : @(kSecTrustSettingsResultTrustRoot),
			} ];
			status = SecTrustSettingsSetTrustSettings(cert, kSecTrustSettingsDomainUser, (__bridge CFArrayRef)settings);
			CFRelease(ssl);
			if (status != errSecSuccess) {
				result = message(status, @"trusting it");
			}
		}
	} else {
		status = SecTrustSettingsRemoveTrustSettings(cert, kSecTrustSettingsDomainUser);
		if (status != errSecSuccess && status != errSecItemNotFound) {
			result = message(status, @"no longer trusting it");
		}
	}
	CFRelease(cert);
	return result;
}
