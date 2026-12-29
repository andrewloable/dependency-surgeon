// SPDX-License-Identifier: MIT
#import "MiniObjc/MOText.h"

@implementation MOText

+ (NSString *)initialsOf:(NSString *)name {
    NSMutableString *out = [NSMutableString string];
    for (NSString *part in [name componentsSeparatedByString:@" "]) {
        if (part.length > 0) {
            [out appendString:[part substringToIndex:1]];
        }
    }
    return out;
}

+ (NSString *)join:(NSArray<NSString *> *)parts with:(NSString *)separator {
    return [parts componentsJoinedByString:separator];
}

@end

@implementation NSString (MiniObjc)

- (NSString *)mo_trimmed {
    return [self stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
}

@end
