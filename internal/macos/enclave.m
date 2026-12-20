// The local certificate authority's private key (TODO item 95), for the
// Go code in enclave.go: a P-256 key made in this Mac's Secure Enclave,
// which never leaves its hardware, not even to this process. The keychain
// keeps a reference to it, in the data-protection keychain under the app's
// own access group (its team and bundle ID, which its provisioning profile
// allows), so dev and release builds keep their own.
//
// Tested on 2026-12-12 before relying on it: a key made with only
// kSecAccessControlPrivateKeyUsage signs with nobody asked, and with
// AfterFirstUnlockThisDeviceOnly it signs with the screen locked too,
// whenever the Mac has been unlocked once since it started; with
// WhenUnlocked it refused while locked. So renewal works unattended.
//
// The Security framework calls here don't touch the UI, so they run on
// any thread.

#import <Security/Security.h>
#import <SystemConfiguration/SystemConfiguration.h>

#include "common.h"
#include "enclave.h"

// message returns a description of status for *err, and status itself.
static int failed(OSStatus status, NSString *what, char **err) {
	NSString *m = (__bridge_transfer NSString *)SecCopyErrorMessageString(status, NULL);
	*err = strdup([NSString stringWithFormat:@"%@: %@ (%d)", what, m ?: @"unknown error", (int)status].UTF8String);
	return (int)status;
}

// errorStatus returns a CFError's code as an OSStatus, for failed.
static OSStatus errorStatus(CFErrorRef e) {
	NSError *err = (__bridge_transfer NSError *)e;
	return err ? (OSStatus)err.code : errSecInternalError;
}

static NSDictionary *query(const char *group, const char *tag) {
	return @{
		(id)kSecClass : (id)kSecClassKey,
		(id)kSecAttrKeyClass : (id)kSecAttrKeyClassPrivate,
		(id)kSecAttrApplicationTag : [str(tag) dataUsingEncoding:NSUTF8StringEncoding],
		(id)kSecAttrAccessGroup : str(group),
		(id)kSecUseDataProtectionKeychain : @YES,
	};
}

// find returns the key (to release), or NULL with *status set.
static SecKeyRef find(const char *group, const char *tag, OSStatus *status) {
	NSMutableDictionary *q = [query(group, tag) mutableCopy];
	q[(id)kSecReturnRef] = @YES;
	CFTypeRef found = NULL;
	*status = SecItemCopyMatching((__bridge CFDictionaryRef)q, &found);
	return *status == errSecSuccess ? (SecKeyRef)found : NULL;
}

// make makes the key in the Secure Enclave and keeps it, or returns NULL
// with *status set.
static SecKeyRef make(const char *group, const char *tag, OSStatus *status) {
	CFErrorRef e = NULL;
	SecAccessControlRef ac = SecAccessControlCreateWithFlags(NULL, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
	                                                         kSecAccessControlPrivateKeyUsage, &e);
	if (ac == NULL) {
		*status = errorStatus(e);
		return NULL;
	}
	NSDictionary *attrs = @{
		(id)kSecAttrKeyType : (id)kSecAttrKeyTypeECSECPrimeRandom,
		(id)kSecAttrKeySizeInBits : @256,
		(id)kSecAttrTokenID : (id)kSecAttrTokenIDSecureEnclave,
		(id)kSecUseDataProtectionKeychain : @YES,
		(id)kSecAttrAccessGroup : str(group),
		(id)kSecAttrLabel : @"Llama Swap Launcher: local certificate authority",
		(id)kSecPrivateKeyAttrs : @{
			(id)kSecAttrIsPermanent : @YES,
			(id)kSecAttrApplicationTag : [str(tag) dataUsingEncoding:NSUTF8StringEncoding],
			(id)kSecAttrAccessControl : (__bridge id)ac,
		},
	};
	SecKeyRef key = SecKeyCreateRandomKey((__bridge CFDictionaryRef)attrs, &e);
	CFRelease(ac);
	*status = key ? errSecSuccess : errorStatus(e);
	return key;
}

int lsl_enclave_public(const char *group, const char *tag, int create, unsigned char *out, char **err) {
	OSStatus status;
	SecKeyRef key = find(group, tag, &status);
	if (key == NULL && status == errSecItemNotFound && create) {
		key = make(group, tag, &status);
		if (key == NULL) {
			return failed(status, @"making a key in the Secure Enclave", err);
		}
	}
	if (key == NULL) {
		return status == errSecItemNotFound ? status : failed(status, @"finding the key in the keychain", err);
	}
	SecKeyRef pub = SecKeyCopyPublicKey(key);
	CFRelease(key);
	CFErrorRef e = NULL;
	CFDataRef data = pub ? SecKeyCopyExternalRepresentation(pub, &e) : NULL;
	if (pub) {
		CFRelease(pub);
	}
	if (data == NULL || CFDataGetLength(data) != 65) {
		if (data) {
			CFRelease(data);
		}
		return failed(e ? errorStatus(e) : errSecInternalError, @"reading the key's public half", err);
	}
	memcpy(out, CFDataGetBytePtr(data), 65);
	CFRelease(data);
	return 0;
}

int lsl_enclave_sign(const char *group, const char *tag, const unsigned char *digest, unsigned char *sig, int *sig_len, char **err) {
	OSStatus status;
	SecKeyRef key = find(group, tag, &status);
	if (key == NULL) {
		return failed(status, @"finding the key in the keychain", err);
	}
	CFErrorRef e = NULL;
	CFDataRef d = CFDataCreate(NULL, digest, 32);
	CFDataRef s = SecKeyCreateSignature(key, kSecKeyAlgorithmECDSASignatureDigestX962SHA256, d, &e);
	CFRelease(d);
	CFRelease(key);
	if (s == NULL) {
		return failed(errorStatus(e), @"signing with the Secure Enclave", err);
	}
	CFIndex n = CFDataGetLength(s);
	if (n > 72) {
		CFRelease(s);
		return failed(errSecInternalError, @"the Secure Enclave's signature is too long", err);
	}
	memcpy(sig, CFDataGetBytePtr(s), (size_t)n);
	*sig_len = (int)n;
	CFRelease(s);
	return 0;
}

int lsl_enclave_delete(const char *group, const char *tag) {
	OSStatus status = SecItemDelete((__bridge CFDictionaryRef)query(group, tag));
	return status == errSecItemNotFound ? errSecSuccess : status;
}

char *lsl_local_host_name(void) {
	NSString *name = (__bridge_transfer NSString *)SCDynamicStoreCopyLocalHostName(NULL);
	return name.length > 0 ? strdup(name.UTF8String) : NULL;
}
