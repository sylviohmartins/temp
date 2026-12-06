"""Descriptive measures, not a grammar/readability score."""
import argparse,json,re
from pathlib import Path
from collections import Counter
from validate_output import urls,estimate_x

def analyze(text,source=None):
    words=re.findall(r'\b\w+\b',text.lower()); sentences=[s for s in re.split(r'[.!?]+(?:\s|$)',text) if s.strip()]
    bigrams=Counter(zip(words,words[1:]))
    return {'characters':len(text),'words':len(words),'mean_words_per_sentence_approx':len(words)/max(1,len(sentences)),'urls':urls(text),'repeated_bigrams':[' '.join(k) for k,v in bigrams.items() if v>1],'x_estimate':estimate_x(text),'compression':1-len(text)/len(source) if source else None}
if __name__=='__main__':
    p=argparse.ArgumentParser();p.add_argument('text',type=Path);p.add_argument('--source',type=Path);a=p.parse_args();print(json.dumps(analyze(a.text.read_text(encoding='utf-8'),a.source.read_text(encoding='utf-8') if a.source else None),ensure_ascii=False,indent=2))
