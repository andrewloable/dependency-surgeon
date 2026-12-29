// SPDX-License-Identifier: GPL-3.0-only
#import <Foundation/Foundation.h>

NS_ASSUME_NONNULL_BEGIN

/// The width in columns that `center:` uses.
FOUNDATION_EXPORT const NSUInteger EXMaxWidth;

/// Small string helpers.
@interface EXText : NSObject

+ (NSString *)slugify:(NSString *)s;
+ (NSString *)truncate:(NSString *)s to:(NSUInteger)n;
+ (NSString *)reverse:(NSString *)s;
+ (BOOL)isPalindrome:(NSString *)s;
+ (NSUInteger)countWords:(NSString *)s;
+ (NSString *)capitalize:(NSString *)s;
+ (NSString *)repeat:(NSString *)s times:(NSInteger)n;
+ (NSString *)padLeft:(NSString *)s to:(NSUInteger)n;
+ (NSString *)padRight:(NSString *)s to:(NSUInteger)n;
+ (NSString *)center:(NSString *)s;

@end

NS_ASSUME_NONNULL_END
