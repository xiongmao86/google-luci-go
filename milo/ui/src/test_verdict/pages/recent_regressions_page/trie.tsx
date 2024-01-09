// Copyright 2024 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

class TrieNode {
  constructor(
    public edge: string,
    public selfCount: number,
    public totalCount: number,
    public children: Map<string, TrieNode>,
  ) {}

  add(suffix: string) {
    const maxEdgeOverlapLength = Math.min(suffix.length, this.edge.length);
    let edgeOverlapLength = 0;

    for (; edgeOverlapLength < maxEdgeOverlapLength; ++edgeOverlapLength) {
      if (this.edge[edgeOverlapLength] !== suffix[edgeOverlapLength]) {
        break;
      }
    }

    if (edgeOverlapLength === suffix.length) {
      this.selfCount += 1;
      this.totalCount += 1;
      return;
    }

    const remainingSuffix = suffix.slice(edgeOverlapLength);
    const remainingSuffixLeadingChar = remainingSuffix[0];

    if (edgeOverlapLength === this.edge.length) {
      const nextNode = this.children.get(remainingSuffixLeadingChar);
      if (nextNode) {
        nextNode.add(remainingSuffix);
      } else {
        this.children.set(
          remainingSuffixLeadingChar,
          new TrieNode(remainingSuffix, 1, 1, new Map()),
        );
      }
      this.totalCount += 1;
      return;
    }

    const commonPrefix = this.edge.slice(0, edgeOverlapLength);
    const remainingEdge = this.edge.slice(edgeOverlapLength);
    const movedNode = new TrieNode(
      remainingEdge,
      this.selfCount,
      this.totalCount,
      this.children,
    );
    const newNode = new TrieNode(remainingSuffix, 1, 1, new Map());
    this.edge = commonPrefix;
    this.selfCount = 0;
    this.totalCount += 1;
    this.children = new Map([
      [remainingEdge[0], movedNode],
      [remainingSuffixLeadingChar, newNode],
    ]);
  }
}

export class Trie {
  private readonly root = new TrieNode('', 0, 0, new Map());

  constructor() {}

  addString(value: string) {
    this.root.add(value);
  }

  getPrefix(minCount: number) {
    let pivot = this.root;
    let prefix = pivot.edge;

    // eslint-disable-next-line no-constant-condition
    visitPivot: while (true) {
      for (const child of pivot.children.values()) {
        if (child.totalCount >= minCount) {
          prefix += child.edge;
          pivot = child;
          continue visitPivot;
        }
      }
      return prefix;
    }
  }
}
