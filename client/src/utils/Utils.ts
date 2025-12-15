
/**
 * Calculate the length of the common prefix between two strings.
 */
function getCommonPrefixLength(a: string, b: string): number {
    let i = 0;
    while (i < a.length && i < b.length && a[i] === b[i]) {
        i++;
    }
    return i;
}

/**
 * Calculate the length of the common suffix between two strings,
 * but not overlapping with the prefix.
 */
function getCommonSuffixLength(a: string, b: string, prefixLen: number): number {
    let i = 0;
    const maxLen = Math.min(a.length - prefixLen, b.length - prefixLen);
    while (i < maxLen && a[a.length - 1 - i] === b[b.length - 1 - i]) {
        i++;
    }
    return i;
}

/**
 * Calculate the minimal diff between oldText and newText.
 * Returns the position, delete count, and insert text needed.
 */
function calculateDiff(oldText: string, newText: string): {
    position: number;
    deleteCount: number;
    insertText: string;
} {
    const prefixLen = getCommonPrefixLength(oldText, newText);
    const suffixLen = getCommonSuffixLength(oldText, newText, prefixLen);

    const deleteCount = oldText.length - prefixLen - suffixLen;
    const insertText = newText.slice(prefixLen, newText.length - suffixLen || undefined);

    return {
        position: prefixLen,
        deleteCount,
        insertText,
    };
}

export { getCommonPrefixLength, getCommonSuffixLength, calculateDiff };
