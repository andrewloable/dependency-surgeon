// SPDX-License-Identifier: GPL-3.0-only
#import "EXText.h"

const NSUInteger EXMaxWidth = 80;

static BOOL EXIsAlnum(unichar c) {
    return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9');
}

@implementation EXText

+ (NSString *)slugify:(NSString *)s {
    NSString *lower = s.lowercaseString;
    NSMutableString *o = [NSMutableString string];
    BOOL gap = NO;
    for (NSUInteger i = 0; i < lower.length; i++) {
        unichar c = [lower characterAtIndex:i];
        if (!EXIsAlnum(c)) {
            gap = YES;
            continue;
        }
        if (gap && o.length > 0) {
            [o appendString:@"-"];
        }
        gap = NO;
        [o appendFormat:@"%C", c];
    }
    return o;
}

+ (NSString *)truncate:(NSString *)s to:(NSUInteger)n {
    return s.length <= n ? s : [s substringToIndex:n];
}

+ (NSString *)reverse:(NSString *)s {
    NSMutableString *o = [NSMutableString string];
    for (NSUInteger i = s.length; i > 0; i--) {
        [o appendFormat:@"%C", [s characterAtIndex:i - 1]];
    }
    return o;
}

+ (BOOL)isPalindrome:(NSString *)s {
    return [s isEqualToString:[self reverse:s]];
}

+ (NSUInteger)countWords:(NSString *)s {
    NSUInteger n = 0;
    for (NSString *word in [s componentsSeparatedByCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet]) {
        n += word.length > 0 ? 1 : 0;
    }
    return n;
}

+ (NSString *)capitalize:(NSString *)s {
    if (s.length == 0) {
        return s;
    }
    return [[s substringToIndex:1].uppercaseString stringByAppendingString:[s substringFromIndex:1]];
}

+ (NSString *)repeat:(NSString *)s times:(NSInteger)n {
    NSMutableString *o = [NSMutableString string];
    for (NSInteger i = 0; i < n; i++) {
        [o appendString:s];
    }
    return o;
}

+ (NSString *)padLeft:(NSString *)s to:(NSUInteger)n {
    return [[self repeat:@" " times:(NSInteger)n - (NSInteger)s.length] stringByAppendingString:s];
}

+ (NSString *)padRight:(NSString *)s to:(NSUInteger)n {
    return [s stringByAppendingString:[self repeat:@" " times:(NSInteger)n - (NSInteger)s.length]];
}

+ (NSString *)center:(NSString *)s {
    NSInteger free = (NSInteger)EXMaxWidth - (NSInteger)s.length;
    return [[self repeat:@" " times:free / 2] stringByAppendingString:s];
}

@end
