import Big from 'big.js';

const MAX_LENGTH = 512;
const expressionCharacters = /^[0-9.()+*/\s-]+$/;

function normalize(input: string) {
  return input.replace(/[\uFF01-\uFF5E]/g, (symbol) => symbol.normalize('NFKC'))
    .replaceAll('×', '*').replaceAll('÷', '/').replaceAll('−', '-');
}

export function looksLikeCalculation(input: string) {
  if (input.length > MAX_LENGTH) return false;
  const text = normalize(input);
  if (text.startsWith('=')) return expressionCharacters.test(text.slice(1)) && /\d/.test(text);
  return expressionCharacters.test(text) && /\d/.test(text) && /[()+*/-]/.test(text.replace(/^[+-]/, ''));
}

export function calculate(input: string) {
  if (input.length > MAX_LENGTH) throw new Error(`算式最多支持 ${MAX_LENGTH} 个字符。`);
  const expression = normalize(input).replace(/^=/, '');
  const tokens = expression.match(/\d+(?:\.\d*)?|\.\d+|\S/g) ?? [];
  let position = 0;
  const syntaxError = () => new Error('算式格式有误，请检查数字、运算符和括号。');

  function factor(): Big {
    const token = tokens[position++];
    if (token === '+') return factor();
    if (token === '-') return factor().neg();
    if (token === '(') {
      const value = sum();
      if (tokens[position++] !== ')') throw syntaxError();
      return value;
    }
    if (token === undefined || !/^(?:\d+(?:\.\d*)?|\.\d+)$/.test(token)) throw syntaxError();
    return new Big(token);
  }

  function product(): Big {
    let value = factor();
    while (tokens[position] === '*' || tokens[position] === '/') {
      const operator = tokens[position++];
      const right = factor();
      if (operator === '/' && right.eq(0)) throw new Error('除数不能为零。');
      value = operator === '*' ? value.times(right) : value.div(right);
    }
    return value;
  }

  function sum(): Big {
    let value = product();
    while (tokens[position] === '+' || tokens[position] === '-') {
      const operator = tokens[position++];
      const right = product();
      value = operator === '+' ? value.plus(right) : value.minus(right);
    }
    return value;
  }

  const result = sum();
  if (position !== tokens.length) throw syntaxError();
  return result.toFixed();
}
