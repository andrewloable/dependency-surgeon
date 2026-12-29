#import "FailureNotice.h"

#import <Toast/UIView+Toast.h>

@implementation FailureNotice

+ (void)showText:(NSString *)text inView:(UIView *)view {
    [view hideAllToasts];
    [view makeToast:text duration:6.0 position:CSToastPositionBottom];
}

@end
