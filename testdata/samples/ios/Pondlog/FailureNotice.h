#import <UIKit/UIKit.h>

NS_ASSUME_NONNULL_BEGIN

/// A short message at the lower edge of a view. It goes away by itself.
@interface FailureNotice : NSObject

+ (void)showText:(NSString *)text inView:(UIView *)view;

@end

NS_ASSUME_NONNULL_END
