export function helper(x: number): number {
  return x + 1;
}

export class Helper {
  inc(x: number): number {
    return helper(x);
  }
}
