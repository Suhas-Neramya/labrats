#!/bin/sh
# Re-run jobs that failed in the first queue pass (image missing pyarrow pin; ai4bharat/IndicNER is gated so use the ungated mirror).
cd "$(dirname "$0")"
r() { n=$1; shift; echo "== $n"; ./dock.sh python run_model.py "$@" > logs/$n.log 2>&1 || echo "FAILED $n"; }
r ramosh_int8 --kind tokcls --model Ramosh99/mixcode_pii_detector_v3 --mode int8 --name ramosh_xlmr
r tamil_exentai_int8 --kind tokcls --model exentai/SriLankan_Tamil_NER --mode int8 --name exentai_tamil
r indicner_fp32 --kind tokcls --model livinNector/IndicNER --mode fp32 --name indicner
r indicner_int8 --kind tokcls --model livinNector/IndicNER --mode int8 --name indicner
r minilm_int8 --kind tokcls --model Negative-Star-Innovators/MiniLM-L6-finetuned-pii-detection --mode int8 --name minilm_pii
r gliner_knowl_fp32 --kind gliner --model knowledgator/gliner-pii-base-v1.0 --mode fp32 --name gliner_knowledgator
for m in PuxAI/PII-Binary-Filter PuxAI/PII-Binary-Filter-Hard-gretel-pii-ready PuxAI/PII-Binary-Filter-Extreme-Recall-Fix agentlans/multilingual-e5-small-pii-detector; do
  b=$(basename $m)
  r bin_${b}_int8 --kind seqcls --model $m --mode int8 --name $b
done
echo FIXDONE
