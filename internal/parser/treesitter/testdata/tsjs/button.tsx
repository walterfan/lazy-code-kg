import * as React from "react";
import { helper } from "./util";

export interface ButtonProps {
  label: string;
}

export class Button extends React.Component<ButtonProps> implements Disposable {
  render() {
    return null;
  }

  dispose(): void {}
}

export const VERSION = "1.0.0";

export type ID = string;
