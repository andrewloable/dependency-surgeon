// SPDX-License-Identifier: MIT
#import <Foundation/Foundation.h>

NS_ASSUME_NONNULL_BEGIN

/// Small text helpers.
@interface MOText : NSObject

+ (NSString *)initialsOf:(NSString *)name;
+ (NSString *)join:(NSArray<NSString *> *)parts with:(NSString *)separator;

@end

/// Used without the name of the library: a search for "MOText" does not find it.
@interface NSString (MiniObjc)

- (NSString *)mo_trimmed;

@end

NS_ASSUME_NONNULL_END
