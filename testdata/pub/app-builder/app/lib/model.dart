part 'model.g.dart';

class Point {
  const Point(this.x, this.y);
  final int x;
  final int y;

  Map<String, Object?> toMap() => _$PointToMap(this);
}
