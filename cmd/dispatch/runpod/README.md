
# building releases

sh Docker/runpod_arti/build_image.sh v0.1.???

# updating replease in 

sh Docker/runpod_arti/runpod_set_image v0.1.???

# Running Jobs

python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N1SKNSEC.yaml PROD

python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2ATGMLT.yaml PROD

python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2CCPBBS.yaml PROD

python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2MGUPNG.yaml PROD

python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2QAEBSP.yaml PROD

python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2SHNOMF.yaml PROD

python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2TTSXXX.yaml PROD

python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/N2XNRPMS.yaml PROD

python Docker/runpod_arti/run_request.py /app/runpod_arti $HOME/arti2/P2LBEBTI.yaml PROD
