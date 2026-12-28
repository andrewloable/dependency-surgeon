// SPDX-License-Identifier: MIT
/// Names a camera. The real work of such a plugin is in its native code.
String cameraLabel(int index) => index == 0 ? 'back' : 'front $index';
