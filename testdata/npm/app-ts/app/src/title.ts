import { slugify } from '@example/strkit/slug';

export function title(s: string): string {
  return slugify(s).slice(0, 20);
}
