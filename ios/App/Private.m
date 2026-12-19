#import "Synko.h"
#include <ifaddrs.h>
#include <arpa/inet.h>
#include <net/if.h>
#include <string.h>

// The pairing token and identity live only in authenticated, encrypted files.
// The device-only encryption key never passes through the WebView.
static NSData *loadKey(BOOL canCreate) {
    NSMutableDictionary *query = [@{
        (__bridge id)kSecClass: (__bridge id)kSecClassGenericPassword,
        (__bridge id)kSecAttrService: NSBundle.mainBundle.bundleIdentifier,
        (__bridge id)kSecAttrAccount: @"Synko.v1.local",
        (__bridge id)kSecReturnData: @YES
    } mutableCopy];
    CFTypeRef value = NULL;
    OSStatus status = SecItemCopyMatching((__bridge CFDictionaryRef)query, &value);
    if (status == errSecSuccess) {
        NSData *data = CFBridgingRelease(value);
        return data.length == 32 ? data : nil;
    }
    if (status != errSecItemNotFound || !canCreate) return nil;
    NSMutableData *data = [NSMutableData dataWithLength:32];
    if (SecRandomCopyBytes(kSecRandomDefault, 32, data.mutableBytes) != errSecSuccess) return nil;
    [query removeObjectForKey:(__bridge id)kSecReturnData];
    query[(__bridge id)kSecAttrAccessible] = (__bridge id)kSecAttrAccessibleWhenUnlockedThisDeviceOnly;
    query[(__bridge id)kSecValueData] = data;
    if (SecItemAdd((__bridge CFDictionaryRef)query, NULL) != errSecSuccess) return nil;
    return data;
}

BOOL SNOpen(SNEmitter emit, NSURL *documents) {
    NSFileManager *fm = NSFileManager.defaultManager;
    NSURL *base = [fm URLsForDirectory:NSApplicationSupportDirectory inDomains:NSUserDomainMask].firstObject;
    NSURL *root = [base URLByAppendingPathComponent:@"Synko" isDirectory:YES];
    if (!root || !documents) return NO;
    for (NSURL *dir in @[root,documents]) {
        if (![fm createDirectoryAtURL:dir withIntermediateDirectories:YES attributes:nil error:NULL]) return NO;
        if (![fm setAttributes:@{NSFileProtectionKey:NSFileProtectionComplete} ofItemAtPath:dir.path error:NULL]) return NO;
        if (![dir setResourceValue:@YES forKey:NSURLIsExcludedFromBackupKey error:NULL]) return NO;
    }
    NSString *voicePath = [root.path stringByAppendingPathComponent:@"Draft.m4a"];
    [fm removeItemAtPath:voicePath error:NULL];
    BOOL newIdentity = ![fm fileExistsAtPath:[root.path stringByAppendingPathComponent:@"Identity.dat"]] &&
                       ![fm fileExistsAtPath:[root.path stringByAppendingPathComponent:@"Library.dat"]];
    NSData *key = loadKey(newIdentity);
    return key.length == 32 && SynkoOpen(SNString(root.path), SNString(documents.path), (void *)key.bytes, emit) == 1;
}

NSString *SNLocalNetworks(void) {
    struct ifaddrs *list = NULL;
    if (getifaddrs(&list) != 0) return @"";
    NSMutableArray<NSString *> *addresses = [NSMutableArray array];
    for (struct ifaddrs *p = list; p != NULL; p = p->ifa_next) {
        if (!p->ifa_name || !p->ifa_addr || !p->ifa_netmask || p->ifa_addr->sa_family != AF_INET ||
            !(p->ifa_flags & IFF_UP) || (p->ifa_flags & (IFF_LOOPBACK | IFF_POINTOPOINT))) continue;
        // Only Ethernet-style LAN interfaces, never cellular, tunnels or AWDL.
        if (strncmp(p->ifa_name, "en", 2) || !p->ifa_name[2] ||
            strspn(p->ifa_name + 2, "0123456789") != strlen(p->ifa_name + 2)) continue;
        uint32_t mask = ntohl(((struct sockaddr_in *)p->ifa_netmask)->sin_addr.s_addr);
        uint32_t host = ~mask;
        if (mask == 0 || (host & (host+1)) != 0) continue;
        char ip[INET_ADDRSTRLEN];
        if (!inet_ntop(AF_INET, &((struct sockaddr_in *)p->ifa_addr)->sin_addr, ip, sizeof(ip))) continue;
        [addresses addObject:[NSString stringWithFormat:@"%s/%d", ip, __builtin_popcount(mask)]];
    }
    freeifaddrs(list);
    return [[addresses sortedArrayUsingSelector:@selector(compare:)] componentsJoinedByString:@" "];
}

NSURL *SNLocation(NSString *identifier) {
    if (identifier.length != 32) return nil;
    char *path = SynkoLocation(SNString(identifier));
    if (!path) return nil;
    NSString *name = [NSString stringWithUTF8String:path];
    free(path);
    return name ? [NSURL fileURLWithPath:name] : nil;
}
